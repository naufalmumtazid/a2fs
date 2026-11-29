package idx

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/naufalmumtazid/a2fs/internal/repository/model"
)

const (
	dateLayout    = "2006-01-02"
	factBatchSize = 1000
)

// FilingMeta identifies a filing. It comes from the caller (the download URL
// already knows ticker, year and period).
type FilingMeta struct {
	EntityCode string // "AADI"
	FiscalYear int    // 2026
	ReportType string // "Q1", "Q2", "Q3" or "Q4"
}

// Fact is one classified XBRL fact, ready to be stored.
type Fact struct {
	Category     string
	Namespace    string
	Concept      string
	Unit         string    // "" if none
	PeriodType   string    // "instant" | "duration"
	Start        time.Time // zero for instant
	End          time.Time // instant date, or duration end
	Dimension    string    // "" if none
	ValueNumeric string    // numeric facts only (exact decimal text)
	ValueText    string    // everything else
}

type SaveResult struct {
	FilingID   int64
	Inserted   int
	Duplicates int // same concept+period+dimension twice in one filing
	Skipped    int // facts without a usable period (set by the importer)
	ByCategory map[string]int
}

// Repository is safe for concurrent use.
type Repository struct {
	db    *gorm.DB
	cache sync.Map // lookup key -> int32 ID, shared by all workers
}

func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

// upsert inserts row, or updates `update` columns when `conflict` already exists.
// The ID of the existing/new row is written back into row (RETURNING id).
func upsert[T any](db *gorm.DB, row *T, conflict, update []string) error {
	cols := make([]clause.Column, len(conflict))
	for i, c := range conflict {
		cols[i] = clause.Column{Name: c}
	}
	return db.Omit(clause.Associations).Clauses(clause.OnConflict{
		Columns:   cols,
		DoUpdates: clause.AssignmentColumns(update),
	}).Create(row).Error
}

// lookupID resolves a lookup-table row to its ID, hitting the DB once per key.
func lookupID[T any](r *Repository, key string, db *gorm.DB, row *T, id func() int32, conflict ...string) (int32, error) {
	if v, ok := r.cache.Load(key); ok {
		return v.(int32), nil
	}
	if err := upsert(db, row, conflict, conflict[:1]); err != nil { // no-op update, just to get the ID back
		return 0, err
	}
	v := id()
	r.cache.Store(key, v)
	return v, nil
}

type resolved struct{ concept, period, dim, unit int32 } // 0 = none

func (r *Repository) resolve(ctx context.Context, f *Fact) (resolved, error) {
	db := r.db.WithContext(ctx)
	var out resolved

	ns := model.Namespace{URI: f.Namespace}
	nsID, err := lookupID(r, "ns\x00"+f.Namespace, db, &ns, func() int32 { return ns.ID }, "uri")
	if err != nil {
		return out, fmt.Errorf("namespace: %w", err)
	}

	c := model.Concept{NamespaceID: nsID, Name: f.Concept}
	out.concept, err = lookupID(r, fmt.Sprintf("c\x00%d\x00%s", nsID, f.Concept), db, &c,
		func() int32 { return c.ID }, "namespace_id", "name")
	if err != nil {
		return out, fmt.Errorf("concept: %w", err)
	}

	p := model.Period{PeriodType: f.PeriodType, EndDate: f.End}
	startKey := ""
	if !f.Start.IsZero() {
		p.StartDate = &f.Start
		startKey = f.Start.Format(dateLayout)
	}
	out.period, err = lookupID(r, fmt.Sprintf("p\x00%s\x00%s\x00%s", f.PeriodType, startKey, f.End.Format(dateLayout)),
		db, &p, func() int32 { return p.ID }, "period_type", "start_date", "end_date")
	if err != nil {
		return out, fmt.Errorf("period: %w", err)
	}

	if f.Dimension != "" {
		d := model.DimensionSet{Raw: f.Dimension}
		out.dim, err = lookupID(r, "d\x00"+f.Dimension, db, &d, func() int32 { return d.ID }, "raw")
		if err != nil {
			return out, fmt.Errorf("dimension: %w", err)
		}
	}
	if f.Unit != "" {
		u := model.Unit{Code: f.Unit}
		out.unit, err = lookupID(r, "u\x00"+f.Unit, db, &u, func() int32 { return u.ID }, "code")
		if err != nil {
			return out, fmt.Errorf("unit: %w", err)
		}
	}
	return out, nil
}

func toModel(ids resolved, f *Fact) model.Fact {
	m := model.Fact{ConceptID: ids.concept, PeriodID: ids.period, Category: f.Category}
	if ids.dim != 0 {
		m.DimensionSetID = &ids.dim
	}
	if ids.unit != 0 {
		m.UnitID = &ids.unit
	}
	if f.ValueNumeric != "" {
		m.ValueNumeric = &f.ValueNumeric
	}
	if f.ValueText != "" {
		m.ValueText = &f.ValueText
	}
	return m
}

// SaveFiling stores one filing atomically. Re-importing the same filing
// replaces its facts (delete + insert in the same transaction).
func (r *Repository) SaveFiling(ctx context.Context, meta FilingMeta, entityName string, periodEnd time.Time, facts []Fact) (*SaveResult, error) {
	res := &SaveResult{ByCategory: make(map[string]int)}
	rows := make([]model.Fact, 0, len(facts))
	seen := make(map[[3]int32]struct{}, len(facts))

	// Lookup IDs first, outside the transaction (idempotent and cached).
	for i := range facts {
		f := &facts[i]
		ids, err := r.resolve(ctx, f)
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", f.Concept, err)
		}
		key := [3]int32{ids.concept, ids.period, ids.dim}
		if _, dup := seen[key]; dup {
			res.Duplicates++
			continue
		}
		seen[key] = struct{}{}
		rows = append(rows, toModel(ids, f))
		res.ByCategory[f.Category]++
	}

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		entity := model.Entity{Code: meta.EntityCode, Name: entityName}
		if err := upsert(tx, &entity, []string{"code"}, []string{"name"}); err != nil {
			return fmt.Errorf("upsert entity: %w", err)
		}

		filing := model.Filing{
			EntityID:   entity.ID,
			FiscalYear: int16(meta.FiscalYear),
			ReportType: meta.ReportType,
			PeriodEnd:  periodEnd,
		}
		if err := upsert(tx, &filing, []string{"entity_id", "fiscal_year", "report_type"}, []string{"period_end"}); err != nil {
			return fmt.Errorf("upsert filing: %w", err)
		}
		res.FilingID = int64(filing.ID)

		if err := tx.Unscoped().Where("filing_id = ?", filing.ID).Delete(&model.Fact{}).Error; err != nil {
			return fmt.Errorf("clear old facts: %w", err)
		}
		for i := range rows {
			rows[i].FilingID = filing.ID
		}
		if err := tx.Omit(clause.Associations).Clauses(clause.OnConflict{
			Columns: []clause.Column{
				{Name: "filing_id"},
				{Name: "concept_id"},
				{Name: "period_id"},
				{Name: "dimension_set_id"},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"unit_id",
				"value_numeric",
				"value_text",
				"category",
			}),
		}).CreateInBatches(rows, factBatchSize).Error; err != nil {
			return fmt.Errorf("upsert facts: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	res.Inserted = len(rows)
	return res, nil
}

// ---------------------------------------------------------------------------
// Read side (used by the API)
// ---------------------------------------------------------------------------

type FilingView struct {
	ID         int64     `json:"id"`
	EntityCode string    `json:"entity_code"`
	EntityName string    `json:"entity_name"`
	FiscalYear int       `json:"fiscal_year"`
	ReportType string    `json:"report_type"`
	PeriodEnd  time.Time `json:"period_end"`
}

type FactView struct {
	Category     string     `json:"category"`
	Namespace    string     `json:"namespace"`
	Concept      string     `json:"concept"`
	PeriodType   string     `json:"period_type"`
	StartDate    *time.Time `json:"start_date,omitempty"`
	EndDate      time.Time  `json:"end_date"`
	Dimension    *string    `json:"dimension,omitempty"`
	Unit         *string    `json:"unit,omitempty"`
	ValueNumeric *string    `json:"value_numeric,omitempty"` // exact decimal as text
	ValueText    *string    `json:"value_text,omitempty"`
}

type FactQuery struct {
	Category string
	Concept  string
	Limit    int
	Offset   int
}

func (r *Repository) ListFilings(ctx context.Context, code string) ([]FilingView, error) {
	var out []FilingView
	err := r.db.WithContext(ctx).Table("filings fl").
		Select("fl.id, e.code AS entity_code, e.name AS entity_name, fl.fiscal_year, fl.report_type, fl.period_end").
		Joins("JOIN entities e ON e.id = fl.entity_id").
		Where("e.code = ?", code).
		Order("fl.fiscal_year DESC, fl.period_end DESC").
		Scan(&out).Error
	return out, err
}

func (r *Repository) ListFacts(ctx context.Context, filingID int64, q FactQuery) ([]FactView, error) {
	if q.Limit <= 0 || q.Limit > 5000 {
		q.Limit = 500
	}
	tx := r.db.WithContext(ctx).Table("facts f").
		Select(`f.category, ns.uri AS namespace, c.name AS concept, p.period_type,
			p.start_date, p.end_date, d.raw AS dimension, u.code AS unit,
			f.value_numeric::text AS value_numeric, f.value_text`).
		Joins("JOIN concepts c ON c.id = f.concept_id").
		Joins("JOIN namespaces ns ON ns.id = c.namespace_id").
		Joins("JOIN periods p ON p.id = f.period_id").
		Joins("LEFT JOIN dimension_sets d ON d.id = f.dimension_set_id").
		Joins("LEFT JOIN units u ON u.id = f.unit_id").
		Where("f.filing_id = ?", filingID)
	if q.Category != "" {
		tx = tx.Where("f.category = ?", q.Category)
	}
	if q.Concept != "" {
		tx = tx.Where("c.name = ?", q.Concept)
	}

	var out []FactView
	err := tx.Order("f.id").Limit(q.Limit).Offset(q.Offset).Scan(&out).Error
	return out, err
}

package daytrade

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/naufalmumtazid/a2fs/internal/repository/model"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

func normalizeEntityCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	for _, suffix := range []string{".JK", ".IDX"} {
		code = strings.TrimSuffix(code, suffix)
	}
	return code
}

type SaveResult struct {
	EntityCode string `json:"entity_code"`
	EntityID   int32  `json:"entity_id"`
	Saved      int    `json:"saved"`
}

// SaveDaily upserts entity and all normalized candles.
func (r *Repository) SaveDaily(ctx context.Context, ticker string, bars []DailyBar) (*SaveResult, error) {
	code := normalizeEntityCode(ticker)
	if code == "" {
		return nil, fmt.Errorf("ticker is required")
	}
	entity := model.Entity{Code: code, Name: code}

	var result SaveResult
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "code"}},
			DoUpdates: clause.AssignmentColumns([]string{"code"}),
		}).Create(&entity).Error; err != nil {
			return fmt.Errorf("upsert entity: %w", err)
		}

		rows := make([]model.DailyPrice, 0, len(bars))
		for _, bar := range bars {
			date := time.Date(bar.TradeDate.UTC().Year(), bar.TradeDate.UTC().Month(), bar.TradeDate.UTC().Day(), 0, 0, 0, 0, time.UTC)
			rows = append(rows, model.DailyPrice{
				EntityID: entity.ID, TradeDate: date,
				Open: bar.Open, High: bar.High, Low: bar.Low, Close: bar.Close,
				AdjClose: bar.AdjClose, Volume: bar.Volume,
			})
		}
		if len(rows) == 0 {
			result = SaveResult{EntityCode: code, EntityID: entity.ID}
			return nil
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "entity_id"}, {Name: "trade_date"}},
			DoUpdates: clause.AssignmentColumns([]string{"open", "high", "low", "close", "adj_close", "volume"}),
		}).CreateInBatches(rows, 500).Error; err != nil {
			return fmt.Errorf("upsert daily prices: %w", err)
		}
		result = SaveResult{EntityCode: code, EntityID: entity.ID, Saved: len(rows)}
		return nil
	})
	return &result, err
}

type DailyPriceView struct {
	TradeDate time.Time `json:"trade_date"`
	Open      float64   `json:"open"`
	High      float64   `json:"high"`
	Low       float64   `json:"low"`
	Close     float64   `json:"close"`
	AdjClose  *float64  `json:"adj_close,omitempty"`
	Volume    int64     `json:"volume"`
}

func (r *Repository) ListDaily(ctx context.Context, ticker string, from, to *time.Time, limit, offset int) ([]DailyPriceView, error) {
	code := normalizeEntityCode(ticker)
	if limit <= 0 || limit > 5000 {
		limit = 500
	}
	tx := r.db.WithContext(ctx).Table("daily_prices dp").
		Select("dp.trade_date, dp.open, dp.high, dp.low, dp.close, dp.adj_close, dp.volume").
		Joins("JOIN entities e ON e.id = dp.entity_id").
		Where("e.code = ?", code)
	if from != nil {
		tx = tx.Where("dp.trade_date >= ?", *from)
	}
	if to != nil {
		tx = tx.Where("dp.trade_date <= ?", *to)
	}
	var out []DailyPriceView
	err := tx.Order("dp.trade_date DESC").Limit(limit).Offset(offset).Scan(&out).Error
	return out, err
}

type StockView struct {
	Code   string  `json:"code"`
	Name   string  `json:"name"`
	Sector string  `json:"sector"`
	Price  float64 `json:"price"`
	Prev   float64 `json:"prev"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Volume int64   `json:"vol"`
	PER    float64 `json:"per"`
	PBV    float64 `json:"pbv"`
	ROE    float64 `json:"roe"`
	DY     float64 `json:"dy"`
	MCap   float64 `json:"mcap"`
}

func (r *Repository) ListStocks(ctx context.Context) ([]StockView, error) {
	var out []StockView
	err := r.db.WithContext(ctx).Raw(`
		SELECT e.code, e.name, ''::text AS sector,
			COALESCE(lp.close, 0)::float8 AS price,
			COALESCE(pp.close, lp.close, 0)::float8 AS prev,
			COALESCE(lp.open, 0)::float8 AS open,
			COALESCE(lp.high, 0)::float8 AS high,
			COALESCE(lp.low, 0)::float8 AS low,
			COALESCE(lp.volume, 0) AS vol,
			0::float8 AS per, 0::float8 AS pbv, 0::float8 AS roe,
			0::float8 AS dy, 0::float8 AS mcap
		FROM entities e
		LEFT JOIN LATERAL (
			SELECT open, high, low, close, volume
			FROM daily_prices dp
			WHERE dp.entity_id = e.id
			ORDER BY trade_date DESC LIMIT 1
		) lp ON true
		LEFT JOIN LATERAL (
			SELECT close
			FROM daily_prices dp
			WHERE dp.entity_id = e.id
			ORDER BY trade_date DESC OFFSET 1 LIMIT 1
		) pp ON true
		WHERE lp.close IS NOT NULL
		ORDER BY e.code`).Scan(&out).Error
	return out, err
}

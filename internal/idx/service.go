package idx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/naufalmumtazid/a2fs/pkg/downloader"
)

const idxURLFormat = "https://www.idx.co.id/Portals/0/StaticData/ListedCompanies/" +
	"Corporate_Actions/New_Info_JSX/Jenis_Informasi/01_Laporan_Keuangan/" +
	"02_Soft_Copy_Laporan_Keuangan//Laporan%%20Keuangan%%20Tahun%%20%d/%s/%s/instance.zip"

// Target is one filing to ingest. Period is "TW1", "TW2", "TW3" or "Audit".
type Target struct {
	Code   string `json:"code"`
	Year   int    `json:"year"`
	Period string `json:"period"`
}

func canonicalPeriod(p string) string {
	p = strings.ToUpper(strings.TrimSpace(p))
	if p == "AUDIT" {
		return "Audit" // IDX folder name is case-sensitive
	}
	return p
}

func (t Target) URL() string {
	return fmt.Sprintf(idxURLFormat, t.Year, canonicalPeriod(t.Period), strings.ToUpper(strings.TrimSpace(t.Code)))
}

type IngestResult struct {
	Target     Target `json:"target"`
	OK         bool   `json:"ok"`
	NotFound   bool   `json:"not_found,omitempty"` // IDX has no such file (not published)
	Error      string `json:"error,omitempty"`
	FilingID   int64  `json:"filing_id,omitempty"`
	Inserted   int    `json:"inserted,omitempty"`
	Duplicates int    `json:"duplicates,omitempty"`
	Skipped    int    `json:"skipped,omitempty"`
	TookMS     int64  `json:"took_ms"`
}

// Service wires downloader -> parser -> database.
type Service struct {
	fetcher  *downloader.CookieFetcher
	importer *Importer
}

func NewService(f *downloader.CookieFetcher, im *Importer) *Service {
	return &Service{fetcher: f, importer: im}
}

// Ingest processes all targets with at most `workers` in parallel.
// The browser starts once (first request); the rest reuse its cookies.
func (s *Service) Ingest(ctx context.Context, targets []Target, workers int) []IngestResult {
	if workers < 1 {
		workers = 1
	}
	results := make([]IngestResult, len(targets))
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup

	for i, t := range targets {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			results[i] = IngestResult{Target: t, Error: ctx.Err().Error()}
			continue
		}
		wg.Add(1)
		go func(i int, t Target) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = s.ingestOne(ctx, t)
		}(i, t)
	}
	wg.Wait()
	return results
}

func (s *Service) ingestOne(ctx context.Context, t Target) IngestResult {
	start := time.Now()
	out := IngestResult{Target: t}
	fail := func(stage string, err error) IngestResult {
		out.Error = fmt.Sprintf("%s: %v", stage, err)
		out.TookMS = time.Since(start).Milliseconds()
		slog.Error("ingest failed", "code", t.Code, "year", t.Year, "period", t.Period, "stage", stage, "error", err)
		return out
	}

	reportType, err := ReportTypeFromIDX(t.Period)
	if err != nil {
		return fail("period", err)
	}
	zr, err := s.fetcher.FetchZip(ctx, t.URL())
	if errors.Is(err, downloader.ErrNotFound) {
		// IDX has no such file: not published. Nothing to retry, so skip quietly.
		out.NotFound = true
		out.Error = "not published on IDX (HTTP 404)"
		out.TookMS = time.Since(start).Milliseconds()
		slog.Info("filing not found, skipping", "code", t.Code, "year", t.Year, "period", t.Period)
		return out
	}
	if err != nil {
		return fail("download", err)
	}
	res, err := s.importer.Import(ctx, zr, FilingMeta{
		EntityCode: strings.ToUpper(strings.TrimSpace(t.Code)),
		FiscalYear: t.Year,
		ReportType: reportType,
	})
	if err != nil {
		return fail("import", err)
	}

	out.OK = true
	out.FilingID = res.FilingID
	out.Inserted = res.Inserted
	out.Duplicates = res.Duplicates
	out.Skipped = res.Skipped
	out.TookMS = time.Since(start).Milliseconds()
	return out
}

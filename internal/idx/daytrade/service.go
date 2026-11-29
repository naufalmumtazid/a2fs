package daytrade

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// DailyBar is one normalized Yahoo daily candle.
type DailyBar struct {
	TradeDate time.Time `json:"trade_date"`
	Open      float64   `json:"open"`
	High      float64   `json:"high"`
	Low       float64   `json:"low"`
	Close     float64   `json:"close"`
	AdjClose  *float64  `json:"adj_close,omitempty"`
	Volume    int64     `json:"volume"`
}

type Service struct {
	client *http.Client
}

func NewService() *Service {
	return &Service{client: &http.Client{Timeout: 20 * time.Second}}
}

func normalizeTicker(ticker string) string {
	out := strings.ToUpper(strings.TrimSpace(ticker))
	for _, suffix := range []string{".JK", ".IDX"} {
		out = strings.TrimSuffix(out, suffix)
	}
	return out
}

func YahooTicker(ticker string) string {
	code := normalizeTicker(ticker)
	if strings.Contains(code, ".") || strings.HasPrefix(code, "^") {
		return code
	}
	return code + ".JK"
}

func (s *Service) FetchDaily(ctx context.Context, ticker string, from, to time.Time) ([]DailyBar, error) {
	code := YahooTicker(ticker)
	url := fmt.Sprintf(
		"https://query1.finance.yahoo.com/v8/finance/chart/%s?interval=1d&period1=%d&period2=%d&events=div%%2Csplit",
		code, from.Unix(), to.Unix())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")

	res, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Yahoo Finance returned status %d for %s", res.StatusCode, code)
	}

	var out ChartResp
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode Yahoo response: %w", err)
	}
	if out.Chart.Error != nil {
		return nil, fmt.Errorf("Yahoo Finance error: %v", out.Chart.Error)
	}
	if len(out.Chart.Result) == 0 {
		return nil, fmt.Errorf("Yahoo Finance returned no chart data for %s", code)
	}

	result := out.Chart.Result[0]
	quoteCount := len(result.Indicators.Quote)
	adjCount := len(result.Indicators.AdjClose)
	bars := make([]DailyBar, 0, len(result.Timestamp))

	for i, ts := range result.Timestamp {
		if quoteCount == 0 {
			continue
		}
		q := result.Indicators.Quote[0]
		if i >= len(q.Open) || i >= len(q.High) || i >= len(q.Low) || i >= len(q.Close) {
			continue
		}
		if q.Open[i] == nil || q.High[i] == nil || q.Low[i] == nil || q.Close[i] == nil {
			continue
		}

		var adj *float64
		if adjCount > 0 && i < len(result.Indicators.AdjClose[0].AdjClose) {
			adj = result.Indicators.AdjClose[0].AdjClose[i]
		}
		var volume int64
		if i < len(q.Volume) && q.Volume[i] != nil {
			volume = *q.Volume[i]
		}

		bars = append(bars, DailyBar{
			TradeDate: time.Unix(ts, 0).UTC(),
			Open:      *q.Open[i],
			High:      *q.High[i],
			Low:       *q.Low[i],
			Close:     *q.Close[i],
			AdjClose:  adj,
			Volume:    volume,
		})
	}
	return bars, nil
}

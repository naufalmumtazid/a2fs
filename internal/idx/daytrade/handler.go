package daytrade

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type Job struct {
	ID        string      `json:"id"`
	Status    string      `json:"status"` // running | done | failed
	Ticker    string      `json:"ticker"`
	StartedAt time.Time   `json:"started_at"`
	Result    *SaveResult `json:"result,omitempty"`
	Error     string      `json:"error,omitempty"`
}

type Handler struct {
	ctx  context.Context
	svc  *Service
	repo *Repository
	mu   sync.Mutex
	jobs map[string]*Job
}

func NewHandler(ctx context.Context, svc *Service, repo *Repository) *Handler {
	return &Handler{ctx: ctx, svc: svc, repo: repo, jobs: make(map[string]*Job)}
}

func RegisterRoutes(r gin.IRouter, h *Handler) {
	api := r.Group("/api/daytrade")
	api.POST("/prices/ingest", h.startIngest)
	api.GET("/prices/ingest/:id", h.getJob)
	api.GET("/prices/:symbol", h.listPrices)

	market := r.Group("/api/market")
	market.GET("/stocks", h.listStocks)
	market.GET("/indices", h.listIndices)
}

type IngestRequest struct {
	Ticker string `json:"ticker" binding:"required"`
	Months int    `json:"months"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
}

func (h *Handler) startIngest(c *gin.Context) {
	var req IngestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	to := time.Now().UTC()
	from := to.AddDate(0, -6, 0)
	if req.Months > 0 {
		from = to.AddDate(0, -req.Months, 0)
	}
	if req.From != "" {
		parsed, err := time.Parse("2006-01-02", req.From)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date; use YYYY-MM-DD"})
			return
		}
		from = parsed
	}
	if req.To != "" {
		parsed, err := time.Parse("2006-01-02", req.To)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date; use YYYY-MM-DD"})
			return
		}
		to = parsed.Add(24 * time.Hour)
	}

	job := h.newJob(strings.ToUpper(strings.TrimSpace(req.Ticker)))
	go func(jobID, ticker string, from, to time.Time) {
		bars, err := h.svc.FetchDaily(h.ctx, ticker, from, to)
		if err != nil {
			h.finishJob(jobID, nil, err)
			return
		}
		result, err := h.repo.SaveDaily(h.ctx, ticker, bars)
		h.finishJob(jobID, result, err)
	}(job.ID, req.Ticker, from, to)

	c.JSON(http.StatusAccepted, gin.H{
		"job_id":     job.ID,
		"ticker":     normalizeEntityCode(req.Ticker),
		"status_url": "/api/daytrade/prices/ingest/" + job.ID,
	})
}

func (h *Handler) newJob(ticker string) *Job {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	job := &Job{ID: hex.EncodeToString(b), Status: "running", Ticker: ticker, StartedAt: time.Now()}
	h.mu.Lock()
	h.jobs[job.ID] = job
	h.mu.Unlock()
	return job
}

func (h *Handler) finishJob(id string, result *SaveResult, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if job := h.jobs[id]; job != nil {
		job.Result = result
		if err != nil {
			job.Status = "failed"
			job.Error = err.Error()
		} else {
			job.Status = "done"
		}
	}
}

func (h *Handler) getJob(c *gin.Context) {
	h.mu.Lock()
	job, exists := h.jobs[c.Param("id")]
	var copyJob Job
	if exists {
		copyJob = *job
	}
	h.mu.Unlock()
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	c.JSON(http.StatusOK, copyJob)
}

func (h *Handler) listPrices(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	var from, to *time.Time
	if value := c.Query("from"); value != "" {
		parsed, err := time.Parse("2006-01-02", value)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid from date; use YYYY-MM-DD"})
			return
		}
		from = &parsed
	}
	if value := c.Query("to"); value != "" {
		parsed, err := time.Parse("2006-01-02", value)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid to date; use YYYY-MM-DD"})
			return
		}
		to = &parsed
	}
	out, err := h.repo.ListDaily(c.Request.Context(), c.Param("symbol"), from, to, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"symbol": normalizeEntityCode(c.Param("symbol")), "data": out})
}

func (h *Handler) listStocks(c *gin.Context) {
	out, err := h.repo.ListStocks(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *Handler) listIndices(c *gin.Context) {
	type IndexSpec struct {
		Code   string `json:"code"`
		Name   string `json:"name"`
		Ticker string `json:"-"`
	}
	specs := []IndexSpec{
		{Code: "IXIC", Name: "NASDAQ Composite", Ticker: "^IXIC"},
		{Code: "IHSG", Name: "Jakarta Composite Index", Ticker: "^JKSE"},
		{Code: "DJI", Name: "Dow Jones Industrial Average", Ticker: "^DJI"},
		{Code: "SPX", Name: "S&P 500", Ticker: "^GSPC"},
	}
	to := time.Now().UTC()
	from := to.AddDate(0, -6, 0)
	out := make([]gin.H, 0, len(specs))
	for _, spec := range specs {
		bars, err := h.svc.FetchDaily(c.Request.Context(), spec.Ticker, from, to)
		if err != nil {
			out = append(out, gin.H{"code": spec.Code, "name": spec.Name, "candles": []any{}, "error": err.Error()})
			continue
		}
		candles := make([]gin.H, 0, len(bars))
		for _, bar := range bars {
			candles = append(candles, gin.H{"time": bar.TradeDate.UnixMilli(), "close": bar.Close, "open": bar.Open, "high": bar.High, "low": bar.Low, "volume": bar.Volume})
		}
		out = append(out, gin.H{"code": spec.Code, "name": spec.Name, "candles": candles})
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

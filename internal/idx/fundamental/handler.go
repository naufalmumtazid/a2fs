package idx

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

// Job tracks one background ingest run (in memory: lost on restart).
type Job struct {
	ID        string         `json:"id"`
	Status    string         `json:"status"` // "running" | "done"
	StartedAt time.Time      `json:"started_at"`
	Results   []IngestResult `json:"results,omitempty"`
}

type Handler struct {
	ctx  context.Context // app lifetime, NOT the request: ingest outlives the HTTP call
	svc  *Service
	repo *Repository

	mu   sync.Mutex
	jobs map[string]*Job
}

func NewHandler(ctx context.Context, svc *Service, repo *Repository) *Handler {
	return &Handler{ctx: ctx, svc: svc, repo: repo, jobs: make(map[string]*Job)}
}

func RegisterRoutes(r gin.IRouter, h *Handler) {
	fundamental := r.Group("/api/fundamental")
	fundamental.POST("/ingest", h.startIngest)
	fundamental.GET("/ingest/:id", h.getJob)
	fundamental.GET("/entities/:code/filings", h.listFilings)
	fundamental.GET("/filings/:id/facts", h.listFacts)

	// Backward-compatible aliases for clients using the original API.
	legacy := r.Group("/api")
	legacy.POST("/ingest", h.startIngest)
	legacy.GET("/ingest/:id", h.getJob)
	legacy.GET("/entities/:code/filings", h.listFilings)
	legacy.GET("/filings/:id/facts", h.listFacts)
}

type ingestRequest struct {
	Codes   []string `json:"codes" binding:"required,min=1"`
	Year    int      `json:"year" binding:"required"`
	Periods []string `json:"periods" binding:"required,min=1"` // TW1, TW2, TW3, Audit
	Workers int      `json:"workers"`                          // optional, default 6, max 10
}

func (h *Handler) startIngest(c *gin.Context) {
	var req ingestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var targets []Target
	for _, code := range req.Codes {
		for _, p := range req.Periods {
			if _, err := ReportTypeFromIDX(p); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			targets = append(targets, Target{
				Code:   strings.ToUpper(strings.TrimSpace(code)),
				Year:   req.Year,
				Period: p,
			})
		}
	}
	workers := req.Workers
	if workers <= 0 || workers > 10 {
		workers = 1
	}

	job := h.newJob()
	go func() {
		results := h.svc.Ingest(h.ctx, targets, workers)
		h.finishJob(job.ID, results)
	}()

	c.JSON(http.StatusAccepted, gin.H{
		"job_id":     job.ID,
		"targets":    len(targets),
		"status_url": "/api/ingest/" + job.ID,
	})
}

func (h *Handler) newJob() *Job {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	job := &Job{ID: hex.EncodeToString(b), Status: "running", StartedAt: time.Now()}

	h.mu.Lock()
	h.jobs[job.ID] = job
	h.mu.Unlock()
	return job
}

func (h *Handler) finishJob(id string, results []IngestResult) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if j := h.jobs[id]; j != nil {
		j.Status = "done"
		j.Results = results
	}
}

func (h *Handler) getJob(c *gin.Context) {
	h.mu.Lock()
	j, ok := h.jobs[c.Param("id")]
	var cp Job
	if ok {
		cp = *j
	}
	h.mu.Unlock()

	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	c.JSON(http.StatusOK, cp)
}

func (h *Handler) listFilings(c *gin.Context) {
	out, err := h.repo.ListFilings(c.Request.Context(), strings.ToUpper(c.Param("code")))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h *Handler) listFacts(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid filing id"})
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))

	out, err := h.repo.ListFacts(c.Request.Context(), id, FactQuery{
		Category: c.Query("category"),
		Concept:  c.Query("concept"),
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

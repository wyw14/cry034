package http

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	app "github.com/wyw14/cry034/internal/application/migration"
	domain "github.com/wyw14/cry034/internal/domain/migration"
	"go.uber.org/zap"
	"net/http"
)

type Handler struct {
	service  *app.Service
	validate *validator.Validate
}

func NewRouter(service *app.Service, logger *zap.Logger) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	h := &Handler{service: service, validate: validator.New()}
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ready"}) })
	api := r.Group("/api/v1")
	api.POST("/migration-plans/:id/preview", h.preview)
	api.POST("/migration-plans/:id/confirm", h.confirm)
	api.POST("/projects/:id/intake-reviews", h.submitIntake)
	api.GET("/intake-reviews/:id", h.getIntakeReview)
	api.POST("/intake-reviews/:id/resolve", h.resolveIntake)
	_ = logger
	return r
}

type intakeInput struct {
	BatchID    string                   `json:"batch_id" validate:"required"`
	Candidates []domain.IntakeCandidate `json:"candidates" validate:"required,min=1"`
}

func (h *Handler) submitIntake(c *gin.Context) {
	var in intakeInput
	if c.ShouldBindJSON(&in) != nil || h.validate.Struct(in) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "VALIDATION_ERROR"})
		return
	}
	batch, err := h.service.SubmitIntake(c.Request.Context(), in.BatchID, c.Param("id"), in.Candidates)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, batch)
}

func (h *Handler) getIntakeReview(c *gin.Context) {
	batch, err := h.service.IntakeReview(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, batch)
}

func (h *Handler) resolveIntake(c *gin.Context) {
	var in struct {
		Choices map[string]domain.ReviewChoice `json:"choices" validate:"required"`
	}
	if c.ShouldBindJSON(&in) != nil || h.validate.Struct(in) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "VALIDATION_ERROR"})
		return
	}
	batch, err := h.service.ResolveIntake(c.Request.Context(), c.Param("id"), in.Choices)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, batch)
}
func (h *Handler) fail(c *gin.Context, err error) {
	status := 500
	code := "INTERNAL"
	if errors.Is(err, domain.ErrNotFound) {
		status, code = 404, "NOT_FOUND"
	} else if errors.Is(err, domain.ErrConflict) {
		status, code = 409, "CONFLICT"
	} else if errors.Is(err, domain.ErrBlockingRisk) || errors.Is(err, domain.ErrTemplateInactive) {
		status, code = 422, "PLAN_NOT_EXECUTABLE"
	}
	c.JSON(status, gin.H{"code": code, "message": err.Error(), "field_errors": gin.H{}, "request_id": c.GetString("request_id")})
}

type previewInput struct {
	PackageID  string               `json:"package_id" validate:"required"`
	TemplateID string               `json:"template_id" validate:"required"`
	Rules      []domain.MappingRule `json:"rules" validate:"required"`
}

func (h *Handler) preview(c *gin.Context) {
	var in previewInput
	if c.ShouldBindJSON(&in) != nil || h.validate.Struct(in) != nil {
		c.JSON(400, gin.H{"code": "VALIDATION_ERROR", "request_id": c.GetString("request_id")})
		return
	}
	result, err := h.service.Preview(c.Request.Context(), c.Param("id"), in.PackageID, in.TemplateID, in.Rules)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(200, result)
}
func (h *Handler) confirm(c *gin.Context) {
	var in struct {
		Key string `json:"idempotency_key" validate:"required"`
	}
	if c.ShouldBindJSON(&in) != nil || h.validate.Struct(in) != nil {
		c.JSON(400, gin.H{"code": "VALIDATION_ERROR"})
		return
	}
	run, err := h.service.Confirm(c.Request.Context(), c.Param("id"), in.Key)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, run)
}

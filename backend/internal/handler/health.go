package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"agent-365/backend/pkg/response"
)

type HealthHandler struct {
	DB    *gorm.DB
	Redis *redis.Client
}

func NewHealthHandler(db *gorm.DB, redisClient *redis.Client) *HealthHandler {
	return &HealthHandler{DB: db, Redis: redisClient}
}

// Live checks only whether the HTTP process can serve requests.
func (h *HealthHandler) Live(c *gin.Context) {
	response.Success(c, gin.H{"status": "alive"})
}

// Ready checks whether required infrastructure dependencies are reachable.
func (h *HealthHandler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	sqlDB, err := h.DB.DB()
	if err != nil {
		response.Fail(c, http.StatusServiceUnavailable, 50301, "mysql unavailable")
		return
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		response.Fail(c, http.StatusServiceUnavailable, 50301, "mysql unavailable")
		return
	}
	if err := h.Redis.Ping(ctx).Err(); err != nil {
		response.Fail(c, http.StatusServiceUnavailable, 50302, "redis unavailable")
		return
	}

	response.Success(c, gin.H{
		"status": "ready",
		"mysql":  "connected",
		"redis":  "connected",
	})
}

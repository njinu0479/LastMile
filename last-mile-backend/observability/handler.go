package observability

import (
	"net/http"
	"strconv"
	"time"

	"last_mile_backend/core"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes : GET /api/v1/system/metrics, /api/v1/system/logs (관리자 전용)
func RegisterRoutes(r *gin.RouterGroup, jm *core.JWTManager) {
	authAdmin := []gin.HandlerFunc{core.AuthMiddleware(jm), core.AdminMiddleware()}
	g := r.Group("/system")
	g.Use(authAdmin...)
	g.GET("/metrics", getMetrics)
	g.GET("/logs", getLogs)
}

func getMetrics(c *gin.Context) {
	c.JSON(http.StatusOK, defaultCollector.SnapshotMetrics(time.Now()))
}

func getLogs(c *gin.Context) {
	limit := 200
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	afterID := int64(0)
	if v := c.Query("after_id"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			afterID = n
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"entries": defaultCollector.LogsSnapshot(limit, afterID),
	})
}

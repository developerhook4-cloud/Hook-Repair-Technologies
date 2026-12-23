package handlers

import (
	"github.com/gin-gonic/gin"

	"hook-repair/models"
)

// ListAudit — GET /api/:orgId/audit (?entity= para filtrar por tipo de registro).
func ListAudit(c *gin.Context) {
	listResponse(c, "audit", func(opts models.ListOptions) (models.Page[models.AuditEntry], error) {
		return models.GetAudit(currentUser(c), c.Query("entity"), opts)
	})
}

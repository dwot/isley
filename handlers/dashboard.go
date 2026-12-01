package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"isley/logger"
	"isley/service"
)

// DashboardLayoutJSON is the layout the dashboard page embeds: the saved
// one, or the default. On a database error it logs and gives the default,
// so the page still draws.
func DashboardLayoutJSON(c *gin.Context) (layoutJSON string, saved bool) {
	layout, saved, err := ServicesFromContext(c).Dashboard.Layout(c.Request.Context())
	if err != nil {
		logger.Log.WithField("func", "DashboardLayoutJSON").WithError(err).Error("Failed to read dashboard layout")
		layout, saved = service.DefaultDashboardLayout(), false
	}
	raw, _ := json.Marshal(layout)
	return string(raw), saved
}

// GetDashboardLayout serves GET /dashboard/layout: { layout, saved }.
func GetDashboardLayout(c *gin.Context) {
	layout, saved, err := ServicesFromContext(c).Dashboard.Layout(c.Request.Context())
	if err != nil {
		logger.Log.WithField("handler", "GetDashboardLayout").WithError(err).Error("Failed to read dashboard layout")
		apiInternalError(c, "api_database_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"layout": layout, "saved": saved})
}

// SaveDashboardLayout serves PUT /dashboard/layout with a layout as the
// body. A layout that fails validation is a 400 naming each bad field.
func SaveDashboardLayout(c *gin.Context) {
	var layout service.DashboardLayout
	if err := c.ShouldBindJSON(&layout); err != nil {
		apiBadRequest(c, "api_invalid_input")
		return
	}
	saved, err := ServicesFromContext(c).Dashboard.SaveLayout(c.Request.Context(), layout)
	if err != nil {
		if e, ok := service.AsError(err); ok && e.Kind == service.KindInvalid {
			c.JSON(http.StatusBadRequest, gin.H{"error": T(c, "api_invalid_input"), "fields": e.Fields})
			return
		}
		logger.Log.WithField("handler", "SaveDashboardLayout").WithError(err).Error("Failed to save dashboard layout")
		apiInternalError(c, "api_failed_to_save_settings")
		return
	}
	c.JSON(http.StatusOK, gin.H{"layout": saved, "saved": true})
}

// ResetDashboardLayout serves DELETE /dashboard/layout: back to the
// default. It answers with the default layout.
func ResetDashboardLayout(c *gin.Context) {
	if err := ServicesFromContext(c).Dashboard.ResetLayout(c.Request.Context()); err != nil {
		logger.Log.WithField("handler", "ResetDashboardLayout").WithError(err).Error("Failed to reset dashboard layout")
		apiInternalError(c, "api_failed_to_save_settings")
		return
	}
	c.JSON(http.StatusOK, gin.H{"layout": service.DefaultDashboardLayout(), "saved": false})
}

package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"isley/logger"
	"isley/model/types"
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

// sparklinePoints is about how many points a sparkline gets.
const sparklinePoints = 48

// SensorSparklines serves GET /sensors/sparklines?ids=1,2,3&hours=24: a
// short history for each sensor, averaged into about 48 buckets, for the
// dashboard's sensor sparklines. At most DashboardMaxSensors ids; hours is
// 1 to 168 (default 24). Unknown ids are left out.
//
//	{ "sensors": { "3": [[unixMillis, value], ...], ... } }
func SensorSparklines(c *gin.Context) {
	var ids []int
	for _, part := range strings.Split(c.Query("ids"), ",") {
		if id, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || len(ids) > service.DashboardMaxSensors {
		apiBadRequest(c, "api_invalid_input")
		return
	}
	hours := 24
	if v := c.Query("hours"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 168 {
			apiBadRequest(c, "api_invalid_input")
			return
		}
		hours = n
	}

	svc := ServicesFromContext(c)
	to := svc.TimeZones().Now(svc.Clock())
	from := to.Add(-time.Duration(hours) * time.Hour)
	bucket := time.Duration(hours) * time.Hour / sparklinePoints
	if bucket < time.Minute {
		bucket = time.Minute
	}

	out := map[string][][2]float64{}
	for _, id := range ids {
		buckets, err := svc.Sensors.Buckets(c.Request.Context(), id, from, to, bucket)
		if err != nil {
			if service.IsKind(err, service.KindNotFound) {
				continue
			}
			logger.Log.WithField("handler", "SensorSparklines").WithError(err).WithField("sensor", id).Error("Failed to read sensor history")
			apiInternalError(c, "api_sensor_query_failed")
			return
		}
		points := make([][2]float64, 0, len(buckets))
		for _, b := range buckets {
			points = append(points, [2]float64{float64(b.Start.UnixMilli()), b.Avg})
		}
		out[strconv.Itoa(id)] = points
	}
	c.JSON(http.StatusOK, gin.H{"sensors": out})
}

// DashboardZonesJSON is the zone list the dashboard page embeds, [{id,
// name}], so a widget can keep a zone id (stable across renames) and find
// its name, which is how the dashboard's data groups things.
func DashboardZonesJSON(zones []types.Zone) string {
	type zone struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	}
	out := make([]zone, len(zones))
	for i, z := range zones {
		out[i] = zone{ID: z.ID, Name: z.Name}
	}
	raw, _ := json.Marshal(out)
	return string(raw)
}

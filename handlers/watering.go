package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"isley/logger"
	"isley/model/types"
	"isley/service"
)

// WateringSettingsView is what the Settings page shows for watering
// detection.
type WateringSettingsView struct {
	Enabled bool
	MinRise float64
	Choices []float64
}

// WateringSettingsForPage reads the settings for the Settings page; on an
// error it logs and shows the defaults.
func WateringSettingsForPage(c *gin.Context) WateringSettingsView {
	s, err := ServicesFromContext(c).Watering.Settings(c.Request.Context())
	if err != nil {
		logger.Log.WithField("func", "WateringSettingsForPage").WithError(err).Error("Failed to read watering settings")
	}
	return WateringSettingsView{Enabled: s.Enabled, MinRise: s.MinRise, Choices: service.WateringMinRiseChoices}
}

// SaveWateringSettings serves POST /settings/watering: { enabled, min_rise }.
func SaveWateringSettings(c *gin.Context) {
	var body struct {
		Enabled bool    `json:"enabled"`
		MinRise float64 `json:"min_rise"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		apiBadRequest(c, "api_invalid_settings_payload")
		return
	}
	_, err := ServicesFromContext(c).Watering.SaveSettings(c.Request.Context(), service.WateringSettings{Enabled: body.Enabled, MinRise: body.MinRise})
	if err != nil {
		if service.IsKind(err, service.KindInvalid) {
			apiBadRequest(c, "api_invalid_settings_payload")
			return
		}
		logger.Log.WithField("handler", "SaveWateringSettings").WithError(err).Error("Failed to save watering settings")
		apiInternalError(c, "api_failed_to_save_settings")
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": T(c, "api_settings_saved")})
}

// SuggestionJSON is one pending suggestion in GET /suggestions.
type SuggestionJSON struct {
	ID         int       `json:"id"`
	PlantID    int       `json:"plant_id"`
	PlantName  string    `json:"plant_name"`
	SensorName string    `json:"sensor_name"`
	DetectedAt time.Time `json:"detected_at"`
	Kind       string    `json:"kind"`
	Before     float64   `json:"before"`
	After      float64   `json:"after"`
	Note       string    `json:"note"`
}

// SuggestionGroup is suggestions detected together (one watering session).
type SuggestionGroup struct {
	Key         string           `json:"key"`
	DetectedAt  time.Time        `json:"detected_at"`
	Suggestions []SuggestionJSON `json:"suggestions"`
}

// ListSuggestions serves GET /suggestions: the pending suggestions in
// groups, newest first, and the activity types (with their measurements)
// for the review form.
func ListSuggestions(c *gin.Context) {
	pending, err := ServicesFromContext(c).Watering.List(c.Request.Context(), service.SuggestionPending)
	if err != nil {
		logger.Log.WithField("handler", "ListSuggestions").WithError(err).Error("Failed to list suggestions")
		apiInternalError(c, "api_database_error")
		return
	}
	groups := []SuggestionGroup{}
	index := map[string]int{}
	for _, sg := range pending {
		i, ok := index[sg.GroupKey]
		if !ok {
			i = len(groups)
			index[sg.GroupKey] = i
			groups = append(groups, SuggestionGroup{Key: sg.GroupKey, DetectedAt: sg.DetectedAt})
		}
		g := &groups[i]
		if sg.DetectedAt.Before(g.DetectedAt) {
			g.DetectedAt = sg.DetectedAt
		}
		g.Suggestions = append(g.Suggestions, SuggestionJSON{
			ID: sg.ID, PlantID: sg.Plant.ID, PlantName: sg.Plant.Name, SensorName: sg.Sensor.Name,
			DetectedAt: sg.DetectedAt, Kind: sg.Kind, Before: sg.Before, After: sg.After,
			Note: service.DefaultSuggestionNote(sg),
		})
	}
	// The review form's activity types, in the shape the edit dialog uses
	// (metric links for activityMetrics.renderInputs).
	all, err := ServicesFromContext(c).Lookups.ActivityTypes(c.Request.Context())
	if err != nil {
		logger.Log.WithField("handler", "ListSuggestions").WithError(err).Error("Failed to list activity types")
		apiInternalError(c, "api_database_error")
		return
	}
	activityTypes := make([]types.Activity, len(all))
	for i, a := range all {
		links := make([]types.ActivityMetricLink, len(a.Metrics))
		for j, m := range a.Metrics {
			links[j] = types.ActivityMetricLink{MetricID: m.MetricID, Required: m.Required}
		}
		activityTypes[i] = types.Activity{ID: a.ID, Name: a.Name, IsWatering: a.IsWatering, IsFeeding: a.IsFeeding, Metrics: links}
	}
	c.JSON(http.StatusOK, gin.H{
		"groups":         groups,
		"count":          len(pending),
		"activity_types": activityTypes,
	})
}

// AcceptSuggestions serves POST /suggestions/accept: { ids, activity_id?,
// note?, date? (datetime-local, instance zone), measurements? }. Each
// suggestion becomes an activity on its plant.
func AcceptSuggestions(c *gin.Context) {
	var body struct {
		IDs          []int  `json:"ids"`
		ActivityID   int    `json:"activity_id"`
		Note         string `json:"note"`
		Date         string `json:"date"`
		Measurements []struct {
			MetricID int     `json:"metric_id"`
			Value    float64 `json:"value"`
		} `json:"measurements"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		apiBadRequest(c, "api_invalid_input")
		return
	}
	svc := ServicesFromContext(c)
	in := service.AcceptInput{TypeID: body.ActivityID, Note: body.Note}
	if body.Date != "" {
		at, err := svc.TimeZones().ParseInput(body.Date)
		if err != nil {
			apiBadRequest(c, "api_invalid_input")
			return
		}
		in.At = &at
	}
	for _, m := range body.Measurements {
		in.Measurements = append(in.Measurements, service.MeasurementValue{MetricID: m.MetricID, Value: m.Value})
	}
	entries, err := svc.Watering.Accept(c.Request.Context(), body.IDs, in)
	if err != nil {
		apiServiceError(c, err, "api_database_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"accepted": len(entries)})
}

// DismissSuggestions serves POST /suggestions/dismiss: { ids }.
func DismissSuggestions(c *gin.Context) {
	var body struct {
		IDs []int `json:"ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || len(body.IDs) == 0 {
		apiBadRequest(c, "api_invalid_input")
		return
	}
	if err := ServicesFromContext(c).Watering.Dismiss(c.Request.Context(), body.IDs); err != nil {
		apiServiceError(c, err, "api_database_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"dismissed": len(body.IDs)})
}

// PendingSuggestionCount is the nav badge's number; 0 for guests or on
// any error.
func PendingSuggestionCount(c *gin.Context) int {
	n, err := ServicesFromContext(c).Watering.PendingCount(c.Request.Context())
	if err != nil {
		return 0
	}
	return n
}

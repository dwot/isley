package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"isley/logger"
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

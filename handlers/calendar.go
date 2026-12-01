package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"isley/chrono"
	"isley/logger"
	"isley/service"

	"github.com/gin-gonic/gin"
)

// CalendarEvent is one entry in /activities/calendar.
type CalendarEvent struct {
	// Kind is "activity", "status", "start" or "harvest".
	Kind string `json:"kind"`
	// Day is the instance-zone day, YYYY-MM-DD; Date is the instant.
	Day       string    `json:"day"`
	Date      time.Time `json:"date"`
	PlantID   int       `json:"plant_id"`
	PlantName string    `json:"plant_name"`
	// Activity is set for kind "activity", in the same shape as an
	// /activities/list entry so the edit dialog can open it.
	Activity *ActivityLogEntry `json:"activity,omitempty"`
	// Status is the stage name for kinds "status" and "harvest".
	Status string `json:"status,omitempty"`
}

// ListCalendarEvents serves GET /activities/calendar?from=&to=: the
// activities, stage changes, starts and harvests between two days, both
// inclusive and at most service.CalendarMaxDays apart. plant_id and zone_id
// narrow it as they do the activity log.
func ListCalendarEvents(c *gin.Context) {
	fieldLogger := logger.Log.WithField("handler", "ListCalendarEvents")

	var f service.CalendarFilter
	from, errFrom := chrono.ParseDate(strings.TrimSpace(c.Query("from")))
	to, errTo := chrono.ParseDate(strings.TrimSpace(c.Query("to")))
	if errFrom != nil || errTo != nil {
		apiBadRequest(c, "api_invalid_input")
		return
	}
	f.From, f.To = from, to
	if id, err := strconv.Atoi(strings.TrimSpace(c.Query("plant_id"))); err == nil && id > 0 {
		f.PlantID = id
	}
	if id, err := strconv.Atoi(strings.TrimSpace(c.Query("zone_id"))); err == nil && id > 0 {
		f.ZoneID = id
	}

	events, err := ServicesFromContext(c).Activities.Calendar(c.Request.Context(), f)
	if err != nil {
		if e, ok := service.AsError(err); ok && e.Kind == service.KindInvalid {
			apiBadRequest(c, "api_invalid_input")
			return
		}
		fieldLogger.WithError(err).Error("Failed to load calendar events")
		apiInternalError(c, "api_database_error")
		return
	}

	out := make([]CalendarEvent, len(events))
	for i, e := range events {
		ev := CalendarEvent{
			Kind: string(e.Kind), Day: e.Day.String(), Date: e.At,
			PlantID: e.Plant.ID, PlantName: e.Plant.Name,
		}
		if e.Activity != nil {
			entry := toLogEntry(*e.Activity)
			ev.Activity = &entry
		}
		if e.Status != nil {
			ev.Status = string(e.Status.Status)
		}
		out[i] = ev
	}
	c.JSON(http.StatusOK, gin.H{"events": out})
}

package apiv1

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"isley/service"
)

// Watering suggestions: rises on a plant's soil-moisture probe that the
// detector took for a watering, waiting to be accepted (logged as an
// activity) or dismissed. See GET /instance features.watering_detection.

type suggestionJSON struct {
	ID         int       `json:"id"`
	Plant      refJSON   `json:"plant"`
	Sensor     refJSON   `json:"sensor"`
	DetectedAt time.Time `json:"detected_at"`
	Kind       string    `json:"kind"`
	BeforePct  float64   `json:"moisture_before_pct"`
	AfterPct   float64   `json:"moisture_after_pct"`
	RisePoints float64   `json:"rise_points"`
	Group      string    `json:"group"`
	Status     string    `json:"status"`
	ActivityID *int      `json:"activity_id"`
}

func toSuggestionJSON(s service.Suggestion) suggestionJSON {
	return suggestionJSON{
		ID: s.ID, Plant: refJSON{ID: s.Plant.ID, Name: s.Plant.Name}, Sensor: refJSON{ID: s.Sensor.ID, Name: s.Sensor.Name},
		DetectedAt: apiTime(s.DetectedAt), Kind: s.Kind, BeforePct: s.Before, AfterPct: s.After, RisePoints: s.Rise(),
		Group: s.GroupKey, Status: s.Status, ActivityID: s.ActivityID,
	}
}

var suggestionStatuses = map[string]string{
	"pending": service.SuggestionPending, "accepted": service.SuggestionAccepted,
	"dismissed": service.SuggestionDismissed, "matched": service.SuggestionMatched,
	"expired": service.SuggestionExpired, "all": "",
}

func (a *api) listSuggestions(c *gin.Context) {
	page, offset, ok := readOffset(c)
	if !ok {
		return
	}
	problems := map[string]string{}
	status := service.SuggestionPending
	if v := strings.TrimSpace(c.Query("status")); v != "" {
		s, known := suggestionStatuses[v]
		if !known {
			problems["status"] = "must be pending, accepted, dismissed, matched, expired or all"
		}
		status = s
	}
	plantID := 0
	if v := strings.TrimSpace(c.Query("plant_id")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			problems["plant_id"] = "must be a positive integer"
		}
		plantID = n
	}
	if len(problems) > 0 {
		invalid(c, problems)
		return
	}
	all, err := a.svc.Watering.List(c.Request.Context(), status)
	if err != nil {
		writeError(c, err)
		return
	}
	matching := make([]service.Suggestion, 0, len(all))
	for _, s := range all {
		if plantID == 0 || s.Plant.ID == plantID {
			matching = append(matching, s)
		}
	}
	end := offset + page.Limit
	if end > len(matching) {
		end = len(matching)
	}
	if offset > len(matching) {
		offset = len(matching)
	}
	items := make([]suggestionJSON, 0, end-offset)
	for _, s := range matching[offset:end] {
		items = append(items, toSuggestionJSON(s))
	}
	next, ok := nextOffset(c, offset, len(items), len(matching))
	if !ok {
		return
	}
	c.JSON(http.StatusOK, NewList(items, next))
}

func (a *api) acceptSuggestions(c *gin.Context) {
	var req struct {
		IDs            []int                  `json:"ids"`
		ActivityTypeID int                    `json:"activity_type_id"`
		Note           string                 `json:"note"`
		At             *inputTime             `json:"at"`
		Measurements   []measurementValueJSON `json:"measurements"`
	}
	if !bindJSON(c, &req) {
		return
	}
	problems := map[string]string{}
	in := service.AcceptInput{TypeID: req.ActivityTypeID, Note: req.Note, Measurements: toValues(req.Measurements)}
	in.At = a.parseTime("at", req.At, problems)
	if len(problems) > 0 {
		invalid(c, problems)
		return
	}
	entries, err := a.svc.Watering.Accept(c.Request.Context(), req.IDs, in)
	if err != nil {
		writeError(c, err)
		return
	}
	out := make([]activityJSON, len(entries))
	for i, e := range entries {
		out[i] = toEntryJSON(e)
	}
	c.JSON(http.StatusCreated, NewList(out, nil))
}

func (a *api) dismissSuggestions(c *gin.Context) {
	var req struct {
		IDs []int `json:"ids"`
	}
	if !bindJSON(c, &req) {
		return
	}
	ctx := c.Request.Context()
	if err := a.svc.Watering.Dismiss(ctx, req.IDs); err != nil {
		writeError(c, err)
		return
	}
	all, err := a.svc.Watering.List(ctx, service.SuggestionDismissed)
	if err != nil {
		writeError(c, err)
		return
	}
	want := map[int]bool{}
	for _, id := range req.IDs {
		want[id] = true
	}
	out := []suggestionJSON{}
	for _, s := range all {
		if want[s.ID] {
			out = append(out, toSuggestionJSON(s))
		}
	}
	c.JSON(http.StatusOK, NewList(out, nil))
}

package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"isley/scope"
	"isley/service"
)

// Watering suggestions: waterings detected on plants' soil-moisture probes,
// waiting to be logged (accepted) or dismissed.

// addSuggestionTools adds the list tool, and the accept/dismiss tools when
// the key may write.
func (t *tools) addSuggestionTools(s *mcp.Server, write bool) {
	addTool(s, &mcp.Tool{
		Name: "list_watering_suggestions",
		Description: "Waterings detected from plants' soil-moisture probes that haven't been logged yet, newest " +
			"first. Plants watered within half an hour share a group (one session). Ask the grower whether each " +
			"was a watering or a feeding, then accept_watering_suggestions (or dismiss_watering_suggestions if it " +
			"wasn't). status=all includes resolved ones.",
	}, scope.Read, t.listSuggestions)
	if !write {
		return
	}

	addTool(s, &mcp.Tool{
		Name: "accept_watering_suggestions",
		Description: "Log detected waterings: one activity per suggestion, on its plant. activity defaults to the " +
			"watering type (use Feed, say, for a feeding); at defaults to the detected time; note defaults to the " +
			"rise. measurements by metric name, as with log_activity.",
	}, scope.Write, t.acceptSuggestions)

	addTool(s, &mcp.Tool{
		Name:        "dismiss_watering_suggestions",
		Description: "Set detected waterings aside (the probe jumped for another reason, or it's already logged).",
	}, scope.Write, t.dismissSuggestions)
}

type suggestionView struct {
	ID         int     `json:"id"`
	Plant      string  `json:"plant"`
	PlantID    int     `json:"plant_id"`
	Probe      string  `json:"probe"`
	DetectedAt string  `json:"detected_at"`
	BeforePct  float64 `json:"moisture_before_pct"`
	AfterPct   float64 `json:"moisture_after_pct"`
	RisePoints float64 `json:"rise_points"`
	Group      string  `json:"group"`
	Status     string  `json:"status"`
}

func (v view) suggestion(s service.Suggestion) suggestionView {
	return suggestionView{
		ID: s.ID, Plant: s.Plant.Name, PlantID: s.Plant.ID, Probe: s.Sensor.Name, DetectedAt: v.time(s.DetectedAt),
		BeforePct: s.Before, AfterPct: s.After, RisePoints: s.Rise(), Group: s.GroupKey, Status: s.Status,
	}
}

type listSuggestionsInput struct {
	PlantID int    `json:"plant_id,omitempty" jsonschema:"only this plant's"`
	Status  string `json:"status,omitempty" jsonschema:"pending (default) or all"`
}

func (t *tools) listSuggestions(ctx context.Context, in listSuggestionsInput) (result, error) {
	status := service.SuggestionPending
	switch in.Status {
	case "", "pending":
	case "all":
		status = ""
	default:
		return result{}, service.Invalid(map[string]string{"status": "is pending or all"})
	}
	all, err := t.svc.Watering.List(ctx, status)
	if err != nil {
		return result{}, err
	}
	v := t.view()
	out := []suggestionView{}
	var lines []string
	for _, s := range all {
		if in.PlantID > 0 && s.Plant.ID != in.PlantID {
			continue
		}
		sv := v.suggestion(s)
		out = append(out, sv)
		lines = append(lines, fmt.Sprintf("#%d %s +%.0f points at %s", s.ID, s.Plant.Name, s.Rise(), sv.DetectedAt))
	}
	summary := "No detected waterings waiting."
	if len(out) > 0 {
		summary = fmt.Sprintf("%s: %s.", count(len(out), "detected watering"), strings.Join(lines, "; "))
	}
	return result{summary: summary, data: out}, nil
}

type acceptSuggestionsInput struct {
	IDs          []int            `json:"ids" jsonschema:"suggestion ids from list_watering_suggestions"`
	Activity     string           `json:"activity,omitempty" jsonschema:"activity type by name; default the watering type"`
	Note         string           `json:"note,omitempty"`
	At           string           `json:"at,omitempty" jsonschema:"when; default the detected time"`
	Measurements []measurementArg `json:"measurements,omitempty"`
}

func (t *tools) acceptSuggestions(ctx context.Context, in acceptSuggestionsInput) (result, error) {
	ain := service.AcceptInput{Note: in.Note}
	if in.Activity != "" {
		typ, err := t.activityType(ctx, in.Activity)
		if err != nil {
			return result{}, err
		}
		ain.TypeID = typ.ID
	}
	if in.At != "" {
		at, err := t.at("at", in.At)
		if err != nil {
			return result{}, err
		}
		ain.At = &at
	}
	for _, m := range in.Measurements {
		met, err := t.metric(ctx, m.Metric)
		if err != nil {
			return result{}, err
		}
		ain.Measurements = append(ain.Measurements, service.MeasurementValue{MetricID: met.ID, Value: m.Value})
	}
	entries, err := t.svc.Watering.Accept(ctx, in.IDs, ain)
	if err != nil {
		return result{}, err
	}
	v := t.view()
	out := make([]activityView, len(entries))
	names := make([]string, len(entries))
	for i, e := range entries {
		out[i] = v.activity(e.PlantActivity)
		out[i].Plant, out[i].PlantID = e.Plant.Name, e.Plant.ID
		names[i] = e.Plant.Name
	}
	kind := "the detected watering"
	if len(out) > 0 {
		kind = out[0].Type
	}
	return result{summary: fmt.Sprintf("Logged %s for %s.", kind, strings.Join(names, ", ")), data: out}, nil
}

type dismissSuggestionsInput struct {
	IDs []int `json:"ids" jsonschema:"suggestion ids from list_watering_suggestions"`
}

func (t *tools) dismissSuggestions(ctx context.Context, in dismissSuggestionsInput) (result, error) {
	if err := t.svc.Watering.Dismiss(ctx, in.IDs); err != nil {
		return result{}, err
	}
	return result{summary: fmt.Sprintf("Dismissed %s.", count(len(in.IDs), "detected watering")), data: map[string]any{"dismissed": in.IDs}}, nil
}

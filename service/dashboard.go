package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
)

// The dashboard is a list of widgets drawn in order on a 12-column grid
// (web/static/js/dashboard/). The admin's arrangement is one JSON document
// in the settings table; with none saved, DefaultDashboardLayout is used.
// See planning/customizable-dashboard.md.

// DashboardLayoutSetting names the settings row that holds the layout.
const DashboardLayoutSetting = "dashboard.layout"

// DashboardLayoutVersion is the layout format this build reads and writes.
const DashboardLayoutVersion = 1

// DashboardMaxWidgets caps how many widgets a layout may hold.
const DashboardMaxWidgets = 30

// DashboardLayout is the dashboard's widgets, in order.
type DashboardLayout struct {
	Version int               `json:"version"`
	Widgets []DashboardWidget `json:"widgets"`
}

// DashboardWidget is one widget: its type, how it displays and how wide
// it is (columns of 12).
type DashboardWidget struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Variant  string         `json:"variant,omitempty"`
	Width    int            `json:"width"`
	Settings map[string]any `json:"settings,omitempty"`
}

// dashboardWidgetType says what a widget type accepts. An empty Variants
// list means the type has one look and no variant may be named.
type dashboardWidgetType struct {
	Variants []string
	// Settings maps each setting the type accepts to a check of its value.
	Settings map[string]func(any) error
}

var dashboardWidgetTypes = map[string]dashboardWidgetType{
	"summary": {},
	"calendar": {
		Variants: []string{"month", "week", "agenda"},
		Settings: map[string]func(any) error{"zone_id": checkPositiveInt},
	},
	"graph": {
		Settings: map[string]func(any) error{
			"zone_id":    checkPositiveInt,
			"sensor_ids": checkIDList(dashboardMaxGraphSensors),
			"range":      checkOneOf("6h", "24h", "7d"),
		},
	},
	"activity": {
		Variants: []string{"list", "table"},
		Settings: map[string]func(any) error{
			"zone_id": checkPositiveInt,
			"count":   checkOneOf("5", "10", "20"),
		},
	},
	"attention": {
		Settings: map[string]func(any) error{
			"zone_id":    checkPositiveInt,
			"water_days": checkOneOf(CareDayChoices...),
			"feed_days":  checkOneOf(CareDayChoices...),
		},
	},
	"suggestions": {},
	"progress": {
		Variants: []string{"bars", "table"},
		Settings: map[string]func(any) error{"zone_id": checkPositiveInt},
	},
	"zones": {Settings: map[string]func(any) error{"zone_id": checkPositiveInt}},
	"plants": {
		Variants: []string{"cards", "table", "compact"},
		Settings: map[string]func(any) error{"zone_id": checkPositiveInt},
	},
	"sensors": {
		Variants: []string{"chips", "sparkline", "table"},
		Settings: map[string]func(any) error{
			"zone_id":    checkPositiveInt,
			"sensor_ids": checkIDList(DashboardMaxSensors),
			"range":      checkOneOf("6h", "24h", "7d"),
		},
	},
}

// DashboardMaxSensors caps how many sensors one widget may pick.
const DashboardMaxSensors = 50

// A graph draws one line per sensor; more than this is unreadable.
const dashboardMaxGraphSensors = 8

// CareDayChoices are the day limits for watering and feeding that Settings
// and the Needs attention widget offer.
var CareDayChoices = []string{"1", "2", "3", "4", "5", "6", "7", "10", "14"}

// Setting values arrive as decoded JSON: numbers are float64.

func asPositiveInt(v any) (int, bool) {
	f, ok := v.(float64)
	if !ok || f < 1 || f != float64(int(f)) {
		return 0, false
	}
	return int(f), true
}

func checkPositiveInt(v any) error {
	if _, ok := asPositiveInt(v); !ok {
		return errors.New("must be a positive whole number")
	}
	return nil
}

func checkIDList(max int) func(any) error {
	return func(v any) error {
		list, ok := v.([]any)
		if !ok {
			return errors.New("must be a list of ids")
		}
		if len(list) > max {
			return fmt.Errorf("has more than %d ids", max)
		}
		seen := map[int]bool{}
		for _, item := range list {
			id, ok := asPositiveInt(item)
			if !ok {
				return errors.New("must be a list of ids")
			}
			if seen[id] {
				return errors.New("names an id twice")
			}
			seen[id] = true
		}
		return nil
	}
}

func checkOneOf(options ...string) func(any) error {
	return func(v any) error {
		s, ok := v.(string)
		if !ok || !contains(options, s) {
			return fmt.Errorf("must be one of %v", options)
		}
		return nil
	}
}

var dashboardWidths = map[int]bool{3: true, 4: true, 6: true, 8: true, 12: true}

var dashboardIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// DefaultDashboardLayout is the dashboard before anyone customizes it:
// the summary bar, the calendar, then every zone.
func DefaultDashboardLayout() DashboardLayout {
	return DashboardLayout{
		Version: DashboardLayoutVersion,
		Widgets: []DashboardWidget{
			{ID: "summary", Type: "summary", Width: 12},
			{ID: "calendar", Type: "calendar", Width: 12},
			{ID: "zones", Type: "zones", Width: 12},
		},
	}
}

// DashboardService reads and saves the dashboard layout.
type DashboardService struct {
	deps Deps
}

// Layout returns the saved layout, or the default when none is saved.
// saved says which. A saved layout this build can't read (corrupt, or
// written by a newer version) also gives the default, so the dashboard
// always draws.
func (s *DashboardService) Layout(ctx context.Context) (layout DashboardLayout, saved bool, err error) {
	var raw string
	err = s.deps.DB.QueryRowContext(ctx,
		"SELECT value FROM settings WHERE name = $1 ORDER BY id LIMIT 1", DashboardLayoutSetting).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultDashboardLayout(), false, nil
	}
	if err != nil {
		return DashboardLayout{}, false, fmt.Errorf("read dashboard layout: %w", err)
	}
	if err := json.Unmarshal([]byte(raw), &layout); err != nil || ValidateDashboardLayout(layout) != nil {
		return DefaultDashboardLayout(), false, nil
	}
	return layout, true, nil
}

// SaveLayout checks and saves a layout.
func (s *DashboardService) SaveLayout(ctx context.Context, layout DashboardLayout) (DashboardLayout, error) {
	if err := ValidateDashboardLayout(layout); err != nil {
		return DashboardLayout{}, err
	}
	raw, err := json.Marshal(layout)
	if err != nil {
		return DashboardLayout{}, fmt.Errorf("encode dashboard layout: %w", err)
	}
	err = inTx(ctx, s.deps.DB, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE settings SET value = $1 WHERE name = $2", string(raw), DashboardLayoutSetting)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return nil
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO settings (name, value) VALUES ($1, $2)", DashboardLayoutSetting, string(raw))
		return err
	})
	if err != nil {
		return DashboardLayout{}, fmt.Errorf("save dashboard layout: %w", err)
	}
	return layout, nil
}

// ResetLayout forgets the saved layout, so the default is used again.
func (s *DashboardService) ResetLayout(ctx context.Context) error {
	if _, err := s.deps.DB.ExecContext(ctx, "DELETE FROM settings WHERE name = $1", DashboardLayoutSetting); err != nil {
		return fmt.Errorf("reset dashboard layout: %w", err)
	}
	return nil
}

// ValidateDashboardLayout reports every problem with a layout at once.
// Fields are named "widgets[2].width" and so on.
func ValidateDashboardLayout(layout DashboardLayout) error {
	v := &Validation{}
	if layout.Version != DashboardLayoutVersion {
		v.Add("version", "must be "+strconv.Itoa(DashboardLayoutVersion))
	}
	if len(layout.Widgets) > DashboardMaxWidgets {
		v.Add("widgets", "has more than "+strconv.Itoa(DashboardMaxWidgets)+" widgets")
	}
	seen := map[string]bool{}
	for i, w := range layout.Widgets {
		field := func(name string) string { return fmt.Sprintf("widgets[%d].%s", i, name) }
		if !dashboardIDRe.MatchString(w.ID) {
			v.Add(field("id"), "must be 1-40 letters, digits, - or _")
		} else if seen[w.ID] {
			v.Add(field("id"), "is used twice")
		}
		seen[w.ID] = true

		kind, ok := dashboardWidgetTypes[w.Type]
		if !ok {
			v.Add(field("type"), "is not a widget type")
			continue
		}
		if w.Variant != "" && !contains(kind.Variants, w.Variant) {
			v.Add(field("variant"), "is not a variant of "+w.Type)
		}
		if !dashboardWidths[w.Width] {
			v.Add(field("width"), "must be 3, 4, 6, 8 or 12")
		}
		for key, value := range w.Settings {
			check, ok := kind.Settings[key]
			if !ok {
				v.Add(field("settings."+key), "is not a setting of "+w.Type)
				continue
			}
			if err := check(value); err != nil {
				v.Add(field("settings."+key), err.Error())
			}
		}
	}
	return v.Err()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

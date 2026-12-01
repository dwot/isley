package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"isley/chrono"
)

// Watering suggestions: the live side of watering detection. Scan runs the
// detector (DetectRises) over the probes of growing plants every few
// minutes and records each new rise as a suggestion, unless a logged
// watering or feeding already covers it. The user accepts (it becomes an
// activity), dismisses, or lets it expire.

// Settings rows.
const (
	WateringEnabledSetting = "watering_detection.enabled"
	WateringMinRiseSetting = "watering_detection.min_rise"
)

// WateringMinRiseChoices are the thresholds Settings offers.
var WateringMinRiseChoices = []float64{4, 5, 6, 8, 10, 12, 15}

const (
	// A logged watering/feeding this close to a rise is the same watering.
	// Logs are sometimes made hours later (see the backtest in the plan).
	SuggestionMatchWindow = 12 * time.Hour
	// Suggestions this close together, on any plants, are one group.
	SuggestionGroupWindow = 30 * time.Minute
	// Pending suggestions older than this expire.
	SuggestionExpireAfter = 7 * 24 * time.Hour
	// How much history each scan reads: enough for the detector's window,
	// settle time and cooldown.
	suggestionLookback = 12 * time.Hour
)

// Suggestion statuses.
const (
	SuggestionPending   = "pending"
	SuggestionAccepted  = "accepted"
	SuggestionDismissed = "dismissed"
	SuggestionMatched   = "matched"
	SuggestionExpired   = "expired"
)

// CodeSuggestionNotFound: no such suggestion, or it's no longer pending.
const CodeSuggestionNotFound = "suggestion_not_found"

// WateringSettings is the instance's watering-detection setup.
type WateringSettings struct {
	Enabled bool
	MinRise float64
}

// Suggestion is a detected watering waiting for the user (or resolved).
type Suggestion struct {
	ID         int
	Plant      Ref
	Sensor     Ref
	DetectedAt time.Time
	Kind       string
	Before     float64
	After      float64
	GroupKey   string
	Status     string
	ActivityID *int
}

// Rise is the size of the jump in moisture points.
func (s Suggestion) Rise() float64 { return s.After - s.Before }

// ScanResult counts what one Scan did.
type ScanResult struct {
	Created, Matched, Expired int
}

// WateringService detects waterings and manages the suggestions.
type WateringService struct {
	deps Deps
}

func (s *WateringService) setting(ctx context.Context, name string) (string, bool, error) {
	var v string
	err := s.deps.DB.QueryRowContext(ctx, "SELECT value FROM settings WHERE name = $1 ORDER BY id LIMIT 1", name).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read setting %s: %w", name, err)
	}
	return v, true, nil
}

func writeSettingTx(ctx context.Context, tx *sql.Tx, name, value string) error {
	res, err := tx.ExecContext(ctx, "UPDATE settings SET value = $1 WHERE name = $2", value, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO settings (name, value) VALUES ($1, $2)", name, value)
	return err
}

// Settings returns the watering-detection settings: off, min rise 8 by
// default.
func (s *WateringService) Settings(ctx context.Context) (WateringSettings, error) {
	out := WateringSettings{MinRise: DefaultDetectorConfig().MinRise}
	if v, ok, err := s.setting(ctx, WateringEnabledSetting); err != nil {
		return out, err
	} else if ok {
		out.Enabled = v == "1"
	}
	if v, ok, err := s.setting(ctx, WateringMinRiseSetting); err != nil {
		return out, err
	} else if ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			out.MinRise = f
		}
	}
	return out, nil
}

// SaveSettings checks and saves the settings.
func (s *WateringService) SaveSettings(ctx context.Context, in WateringSettings) (WateringSettings, error) {
	ok := false
	for _, c := range WateringMinRiseChoices {
		if c == in.MinRise {
			ok = true
		}
	}
	if !ok {
		return WateringSettings{}, Invalid(map[string]string{"min_rise": "is not one of the offered thresholds"})
	}
	enabled := "0"
	if in.Enabled {
		enabled = "1"
	}
	err := inTx(ctx, s.deps.DB, func(tx *sql.Tx) error {
		if err := writeSettingTx(ctx, tx, WateringEnabledSetting, enabled); err != nil {
			return err
		}
		return writeSettingTx(ctx, tx, WateringMinRiseSetting, strconv.FormatFloat(in.MinRise, 'f', -1, 64))
	})
	if err != nil {
		return WateringSettings{}, fmt.Errorf("save watering settings: %w", err)
	}
	return in, nil
}

// SetPlantDetection turns detection on or off for one plant.
func (s *WateringService) SetPlantDetection(ctx context.Context, plantID int, on bool) error {
	if _, err := (&PlantService{deps: s.deps}).Get(ctx, plantID); err != nil {
		return err
	}
	v := 0
	if on {
		v = 1
	}
	if _, err := s.deps.DB.ExecContext(ctx, "UPDATE plant SET detect_watering = $1 WHERE id = $2", v, plantID); err != nil {
		return fmt.Errorf("set plant %d detection: %w", plantID, err)
	}
	return nil
}

// PlantDetection reports whether detection is on for a plant.
func (s *WateringService) PlantDetection(ctx context.Context, plantID int) (bool, error) {
	var v int
	err := s.deps.DB.QueryRowContext(ctx, "SELECT detect_watering FROM plant WHERE id = $1", plantID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, NotFound(CodePlantNotFound, fmt.Sprintf("plant %d does not exist", plantID))
	}
	if err != nil {
		return false, fmt.Errorf("read plant %d detection: %w", plantID, err)
	}
	return v == 1, nil
}

// watchedProbe is a soil-moisture probe on a growing plant with detection on.
type watchedProbe struct {
	sensorID int
	plantID  int
}

func (s *WateringService) watchedProbes(ctx context.Context) ([]watchedProbe, error) {
	rows, err := s.deps.DB.QueryContext(ctx, `
		SELECT s.id, p.id
		FROM plant_sensor ps
		JOIN sensors s ON s.id = ps.sensor_id
		JOIN plant p ON p.id = ps.plant_id
		JOIN plant_status st ON st.id = (
			SELECT psl.status_id FROM plant_status_log psl
			WHERE psl.plant_id = p.id ORDER BY psl.date DESC, psl.id DESC LIMIT 1)
		WHERE st.active = 1 AND p.detect_watering = 1
		  AND (s.type LIKE 'Soil.%' OR (s.type LIKE 'SoilEC.%' AND s.type LIKE '%.Moisture'))
		ORDER BY s.id, p.id`)
	if err != nil {
		return nil, fmt.Errorf("watched probes: %w", err)
	}
	defer rows.Close()
	var out []watchedProbe
	for rows.Next() {
		var p watchedProbe
		if err := rows.Scan(&p.sensorID, &p.plantID); err != nil {
			return nil, fmt.Errorf("scan probe: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *WateringService) readings(ctx context.Context, sensorID int, from, to time.Time) ([]MoistureReading, error) {
	sensors := &SensorService{deps: s.deps}
	var out []MoistureReading
	after := 0
	for {
		points, more, err := sensors.Raw(ctx, sensorID, from, to, after, MaxRawPoints)
		if err != nil {
			return nil, err
		}
		for _, p := range points {
			out = append(out, MoistureReading{At: p.At, Value: p.Value})
		}
		if !more || len(points) == 0 {
			return out, nil
		}
		after = points[len(points)-1].ID
	}
}

// loggedNear is the id of a watering or feeding logged for the plant
// within SuggestionMatchWindow of at, or 0.
func (s *WateringService) loggedNear(ctx context.Context, plantID int, at time.Time) (int, error) {
	z := s.deps.Zones
	var id int
	err := s.deps.DB.QueryRowContext(ctx, `
		SELECT pa.id FROM plant_activity pa
		JOIN activity a ON a.id = pa.activity_id
		WHERE pa.plant_id = $1 AND (a.is_watering OR a.is_feeding)
		  AND pa.date >= $2 AND pa.date <= $3
		ORDER BY pa.date LIMIT 1`,
		plantID, z.ToWall(at.Add(-SuggestionMatchWindow)), z.ToWall(at.Add(SuggestionMatchWindow))).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("logged near: %w", err)
	}
	return id, nil
}

// Scan looks for new waterings, resolves pending suggestions that a log
// now covers, and expires old ones. It does nothing while detection is
// switched off.
func (s *WateringService) Scan(ctx context.Context) (ScanResult, error) {
	var res ScanResult
	settings, err := s.Settings(ctx)
	if err != nil || !settings.Enabled {
		return res, err
	}
	z := s.deps.Zones
	now := s.deps.Clock.Now()
	cfg := DetectorConfig{MinRise: settings.MinRise}.withDefaults()

	probes, err := s.watchedProbes(ctx)
	if err != nil {
		return res, err
	}
	readings := map[int][]MoistureReading{}
	for _, p := range probes {
		r, ok := readings[p.sensorID]
		if !ok {
			if r, err = s.readings(ctx, p.sensorID, now.Add(-suggestionLookback), now); err != nil {
				return res, err
			}
			readings[p.sensorID] = r
		}
		for _, rise := range DetectRises(r, cfg) {
			created, matched, err := s.record(ctx, p, rise, cfg.Cooldown, now)
			if err != nil {
				return res, err
			}
			if created {
				res.Created++
			}
			if matched {
				res.Matched++
			}
		}
	}

	// A watering logged after its suggestion resolves it.
	pending, err := s.List(ctx, SuggestionPending)
	if err != nil {
		return res, err
	}
	for _, sg := range pending {
		if id, err := s.loggedNear(ctx, sg.Plant.ID, sg.DetectedAt); err != nil {
			return res, err
		} else if id > 0 {
			if err := s.resolve(ctx, []int{sg.ID}, SuggestionMatched, &id, now); err != nil {
				return res, err
			}
			res.Matched++
		}
	}

	r, err := s.deps.DB.ExecContext(ctx,
		"UPDATE activity_suggestion SET status = $1, resolved_at = $2 WHERE status = $3 AND detected_at < $4",
		SuggestionExpired, z.ToWall(now), SuggestionPending, z.ToWall(now.Add(-SuggestionExpireAfter)))
	if err != nil {
		return res, fmt.Errorf("expire suggestions: %w", err)
	}
	n, _ := r.RowsAffected()
	res.Expired = int(n)
	return res, nil
}

// record stores one rise unless it's already known. matched says the rise
// was already logged (stored as matched, nothing for the user to do).
func (s *WateringService) record(ctx context.Context, p watchedProbe, rise MoistureRise, cooldown time.Duration, now time.Time) (created, matched bool, err error) {
	z := s.deps.Zones
	var exists int
	err = s.deps.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM activity_suggestion
		WHERE plant_id = $1 AND sensor_id = $2 AND detected_at > $3 AND detected_at < $4`,
		p.plantID, p.sensorID, z.ToWall(rise.At.Add(-cooldown)), z.ToWall(rise.At.Add(cooldown))).Scan(&exists)
	if err != nil {
		return false, false, fmt.Errorf("known rise: %w", err)
	}
	if exists > 0 {
		return false, false, nil
	}

	status := SuggestionPending
	var activityID *int
	if id, err := s.loggedNear(ctx, p.plantID, rise.At); err != nil {
		return false, false, err
	} else if id > 0 {
		status, activityID = SuggestionMatched, &id
	}

	// Join a group within SuggestionGroupWindow, any plant, or start one.
	group := "g" + strconv.FormatInt(rise.At.Unix(), 10)
	var other string
	err = s.deps.DB.QueryRowContext(ctx, `
		SELECT group_key FROM activity_suggestion
		WHERE detected_at >= $1 AND detected_at <= $2 ORDER BY detected_at LIMIT 1`,
		z.ToWall(rise.At.Add(-SuggestionGroupWindow)), z.ToWall(rise.At.Add(SuggestionGroupWindow))).Scan(&other)
	if err == nil {
		group = other
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, false, fmt.Errorf("suggestion group: %w", err)
	}

	var resolvedAt any
	if status != SuggestionPending {
		resolvedAt = z.ToWall(now)
	}
	_, err = s.deps.DB.ExecContext(ctx, `
		INSERT INTO activity_suggestion
			(plant_id, sensor_id, detected_at, kind, before_value, after_value, group_key, status, activity_id, created_at, resolved_at)
		VALUES ($1, $2, $3, 'water', $4, $5, $6, $7, $8, $9, $10)`,
		p.plantID, p.sensorID, z.ToWall(rise.At), rise.Before, rise.After, group, status, activityID, z.ToWall(now), resolvedAt)
	if err != nil {
		return false, false, fmt.Errorf("insert suggestion: %w", err)
	}
	return status == SuggestionPending, status == SuggestionMatched, nil
}

func (s *WateringService) resolve(ctx context.Context, ids []int, status string, activityID *int, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	args := []any{status, activityID, s.deps.Zones.ToWall(now), SuggestionPending}
	marks := make([]string, len(ids))
	for i, id := range ids {
		args = append(args, id)
		marks[i] = "$" + strconv.Itoa(len(args))
	}
	_, err := s.deps.DB.ExecContext(ctx,
		"UPDATE activity_suggestion SET status = $1, activity_id = $2, resolved_at = $3 WHERE status = $4 AND id IN ("+strings.Join(marks, ", ")+")",
		args...)
	if err != nil {
		return fmt.Errorf("resolve suggestions: %w", err)
	}
	return nil
}

// List returns the suggestions with a status ("" for all), newest first.
func (s *WateringService) List(ctx context.Context, status string) ([]Suggestion, error) {
	q := `SELECT g.id, g.plant_id, COALESCE(p.name, ''), g.sensor_id, COALESCE(se.name, ''), g.detected_at, g.kind,
	             g.before_value, g.after_value, g.group_key, g.status, g.activity_id
	      FROM activity_suggestion g
	      LEFT JOIN plant p ON p.id = g.plant_id
	      LEFT JOIN sensors se ON se.id = g.sensor_id`
	var args []any
	if status != "" {
		q += " WHERE g.status = $1"
		args = append(args, status)
	}
	q += " ORDER BY g.detected_at DESC, g.id"
	rows, err := s.deps.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list suggestions: %w", err)
	}
	defer rows.Close()
	out := []Suggestion{}
	for rows.Next() {
		var (
			sg       Suggestion
			at       chrono.Stored
			activity sql.NullInt64
		)
		if err := rows.Scan(&sg.ID, &sg.Plant.ID, &sg.Plant.Name, &sg.Sensor.ID, &sg.Sensor.Name, &at, &sg.Kind,
			&sg.Before, &sg.After, &sg.GroupKey, &sg.Status, &activity); err != nil {
			return nil, fmt.Errorf("scan suggestion: %w", err)
		}
		sg.DetectedAt = s.deps.Zones.FromWall(at.Time)
		if activity.Valid {
			id := int(activity.Int64)
			sg.ActivityID = &id
		}
		out = append(out, sg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list suggestions: %w", err)
	}
	// SQLite may hold mixed text layouts; order in Go to be sure.
	sort.SliceStable(out, func(i, j int) bool { return out[i].DetectedAt.After(out[j].DetectedAt) })
	return out, nil
}

// Dismiss sets pending suggestions aside.
func (s *WateringService) Dismiss(ctx context.Context, ids []int) error {
	return s.resolve(ctx, ids, SuggestionDismissed, nil, s.deps.Clock.Now())
}

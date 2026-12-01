package integration

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/chrono"
	"isley/service"
	"isley/tests/testutil"
)

// wateringFixture: a growing plant with a soil probe, services on a fixed
// clock, detection switched on.
type wateringFixture struct {
	db      *sql.DB
	svc     *service.Services
	clock   *chrono.FixedClock
	plant   int
	sensor  int
	strain  int
	zone    int
	waterID int
}

var wateringNow = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func newWateringFixture(t *testing.T) wateringFixture {
	t.Helper()
	return newWateringFixtureOn(t, testutil.NewTestDB(t))
}

func newWateringFixtureOn(t *testing.T, db *sql.DB) wateringFixture {
	t.Helper()
	f := wateringFixture{db: db, clock: chrono.Fixed(wateringNow)}
	f.svc = testutil.NewServicesWithClock(t, db, f.clock)
	breeder := testutil.SeedBreeder(t, db, "B")
	f.strain = testutil.SeedStrain(t, db, breeder, "S")
	f.zone = testutil.SeedZone(t, db, "Z")
	f.plant, f.sensor = f.growingPlantWithProbe(t, "Plant 1", "Soil.1")
	require.NoError(t, db.QueryRow(`SELECT id FROM activity WHERE name = 'Water'`).Scan(&f.waterID))
	_, err := f.svc.Watering.SaveSettings(context.Background(), service.WateringSettings{Enabled: true, MinRise: 8})
	require.NoError(t, err)
	return f
}

func (f wateringFixture) growingPlantWithProbe(t *testing.T, name, probeType string) (plant, sensor int) {
	t.Helper()
	plant = testutil.SeedPlant(t, f.db, name, f.strain, f.zone)
	setStatus(t, f.db, plant, "Veg", wateringNow.Add(-30*24*time.Hour))
	sensor = testutil.SeedSensor(t, f.db, "ecowitt", "gw", probeType)
	_, err := f.db.Exec(`INSERT INTO plant_sensor (plant_id, sensor_id) VALUES ($1, $2)`, plant, sensor)
	require.NoError(t, err)
	return plant, sensor
}

func setStatus(t *testing.T, db *sql.DB, plant int, status string, at time.Time) {
	t.Helper()
	var id int
	require.NoError(t, db.QueryRow(`SELECT id FROM plant_status WHERE status = $1`, status).Scan(&id))
	_, err := db.Exec(`INSERT INTO plant_status_log (plant_id, status_id, date) VALUES ($1, $2, $3)`,
		plant, id, at.UTC().Format("2006-01-02 15:04:05"))
	require.NoError(t, err)
}

// readings writes a reading a minute for the 6 hours before now: drying
// from 30, then rising by `rise` at riseAt (zero: no rise).
func (f wateringFixture) readings(t *testing.T, sensor int, riseAt time.Time, rise float64) {
	t.Helper()
	tx, err := f.db.Begin()
	require.NoError(t, err)
	for at := wateringNow.Add(-6 * time.Hour); at.Before(wateringNow); at = at.Add(time.Minute) {
		v := 30 - at.Sub(wateringNow.Add(-6*time.Hour)).Hours()*0.5
		if !riseAt.IsZero() && !at.Before(riseAt) {
			v += rise
		}
		_, err := tx.Exec(`INSERT INTO sensor_data (sensor_id, value, create_dt) VALUES ($1, $2, $3)`,
			sensor, v, at.Format("2006-01-02 15:04:05"))
		require.NoError(t, err)
	}
	require.NoError(t, tx.Commit())
}

func pending(t *testing.T, svc *service.Services) []service.Suggestion {
	t.Helper()
	out, err := svc.Watering.List(context.Background(), service.SuggestionPending)
	require.NoError(t, err)
	return out
}

func TestWatering_SwitchedOffDoesNothing(t *testing.T) {
	t.Parallel()
	f := newWateringFixture(t)
	ctx := context.Background()
	_, err := f.svc.Watering.SaveSettings(ctx, service.WateringSettings{Enabled: false, MinRise: 8})
	require.NoError(t, err)
	f.readings(t, f.sensor, wateringNow.Add(-3*time.Hour), 20)

	res, err := f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	assert.Zero(t, res.Created)
	assert.Empty(t, pending(t, f.svc))
}

func TestWatering_RiseBecomesOnePendingSuggestion(t *testing.T) {
	t.Parallel()
	f := newWateringFixture(t)
	ctx := context.Background()
	riseAt := wateringNow.Add(-3 * time.Hour)
	f.readings(t, f.sensor, riseAt, 20)

	res, err := f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Created)
	got := pending(t, f.svc)
	require.Len(t, got, 1)
	assert.Equal(t, f.plant, got[0].Plant.ID)
	assert.Equal(t, "Plant 1", got[0].Plant.Name)
	assert.WithinDuration(t, riseAt, got[0].DetectedAt, 10*time.Minute)
	assert.InDelta(t, 20, got[0].Rise(), 1.5)

	// The next scan sees the same rise and adds nothing.
	f.clock.Advance(10 * time.Minute)
	res, err = f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	assert.Zero(t, res.Created)
	assert.Len(t, pending(t, f.svc), 1)
}

func TestWatering_AlreadyLoggedIsMatchedNotSuggested(t *testing.T) {
	t.Parallel()
	f := newWateringFixture(t)
	ctx := context.Background()
	riseAt := wateringNow.Add(-3 * time.Hour)
	f.readings(t, f.sensor, riseAt, 20)
	testutil.SeedActivity(t, f.db, f.plant, f.waterID, riseAt.Add(-20*time.Minute))

	res, err := f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	assert.Zero(t, res.Created)
	assert.Equal(t, 1, res.Matched)
	assert.Empty(t, pending(t, f.svc))
}

func TestWatering_LaterLogResolvesTheSuggestion(t *testing.T) {
	t.Parallel()
	f := newWateringFixture(t)
	ctx := context.Background()
	riseAt := wateringNow.Add(-3 * time.Hour)
	f.readings(t, f.sensor, riseAt, 20)
	_, err := f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	require.Len(t, pending(t, f.svc), 1)

	// Logged an hour after it happened.
	logged := testutil.SeedActivity(t, f.db, f.plant, f.waterID, riseAt.Add(time.Hour))
	res, err := f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Matched)
	assert.Empty(t, pending(t, f.svc))
	all, err := f.svc.Watering.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, service.SuggestionMatched, all[0].Status)
	require.NotNil(t, all[0].ActivityID)
	assert.Equal(t, logged, *all[0].ActivityID)
}

func TestWatering_PlantsWateredTogetherShareAGroup(t *testing.T) {
	t.Parallel()
	f := newWateringFixture(t)
	ctx := context.Background()
	other, otherSensor := f.growingPlantWithProbe(t, "Plant 2", "Soil.2")
	f.readings(t, f.sensor, wateringNow.Add(-3*time.Hour), 20)
	f.readings(t, otherSensor, wateringNow.Add(-3*time.Hour+10*time.Minute), 15)

	_, err := f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	got := pending(t, f.svc)
	require.Len(t, got, 2)
	assert.ElementsMatch(t, []int{f.plant, other}, []int{got[0].Plant.ID, got[1].Plant.ID})
	assert.Equal(t, got[0].GroupKey, got[1].GroupKey)
}

func TestWatering_SkipsPlantsOptedOutOrHarvested(t *testing.T) {
	t.Parallel()
	f := newWateringFixture(t)
	ctx := context.Background()
	harvested, harvestedSensor := f.growingPlantWithProbe(t, "Done", "Soil.2")
	setStatus(t, f.db, harvested, "Success", wateringNow.Add(-24*time.Hour))
	f.readings(t, f.sensor, wateringNow.Add(-3*time.Hour), 20)
	f.readings(t, harvestedSensor, wateringNow.Add(-3*time.Hour), 20)
	require.NoError(t, f.svc.Watering.SetPlantDetection(ctx, f.plant, false))

	on, err := f.svc.Watering.PlantDetection(ctx, f.plant)
	require.NoError(t, err)
	assert.False(t, on)
	res, err := f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	assert.Zero(t, res.Created)
}

func TestWatering_DismissExpireAndCleanup(t *testing.T) {
	t.Parallel()
	f := newWateringFixture(t)
	ctx := context.Background()
	f.readings(t, f.sensor, wateringNow.Add(-3*time.Hour), 20)
	_, err := f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	got := pending(t, f.svc)
	require.Len(t, got, 1)

	require.NoError(t, f.svc.Watering.Dismiss(ctx, []int{got[0].ID}))
	assert.Empty(t, pending(t, f.svc))

	// An old pending suggestion expires on the next scan.
	_, err = f.db.Exec(`INSERT INTO activity_suggestion (plant_id, sensor_id, detected_at, before_value, after_value, group_key)
		VALUES ($1, $2, $3, 20, 40, 'old')`, f.plant, f.sensor, wateringNow.Add(-8*24*time.Hour).Format("2006-01-02 15:04:05"))
	require.NoError(t, err)
	res, err := f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Expired)

	// Deleting the plant takes its suggestions with it.
	require.NoError(t, f.svc.Plants.Delete(ctx, f.plant))
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM activity_suggestion`).Scan(&n))
	assert.Zero(t, n)
}

func TestWatering_SettingsAreChecked(t *testing.T) {
	t.Parallel()
	f := newWateringFixture(t)
	ctx := context.Background()
	_, err := f.svc.Watering.SaveSettings(ctx, service.WateringSettings{Enabled: true, MinRise: 7})
	assert.True(t, service.IsKind(err, service.KindInvalid))
	got, err := f.svc.Watering.Settings(ctx)
	require.NoError(t, err)
	assert.Equal(t, service.WateringSettings{Enabled: true, MinRise: 8}, got)
}

// seedSuggestion inserts a pending suggestion directly.
func seedSuggestion(t *testing.T, db *sql.DB, plant, sensor int, at time.Time, group string) int {
	t.Helper()
	var id int
	require.NoError(t, db.QueryRow(`INSERT INTO activity_suggestion (plant_id, sensor_id, detected_at, before_value, after_value, group_key)
		VALUES ($1, $2, $3, 28, 44, $4) RETURNING id`, plant, sensor, at.UTC().Format("2006-01-02 15:04:05"), group).Scan(&id))
	return id
}

func TestSuggestions_HTTPAcceptDismiss(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	fix := seedActivityHTTP(t, db)
	plant2 := testutil.SeedPlant(t, db, "Plant 2", 1, 1)
	sensor := testutil.SeedSensor(t, db, "ecowitt", "gw", "Soil.1")
	at := time.Date(2026, 11, 20, 5, 0, 0, 0, time.UTC)
	a := seedSuggestion(t, db, int(fix.PlantID), sensor, at, "g1")
	b := seedSuggestion(t, db, plant2, sensor, at.Add(5*time.Minute), "g1")
	c3 := seedSuggestion(t, db, plant2, sensor, at.Add(48*time.Hour), "g2")

	testutil.SeedAdmin(t, db, "sugg-pw")
	c := server.LoginAsAdmin(t, "sugg-pw")
	csrf := c.FetchMetaCSRFToken("/")

	// The list groups them, newest group first, with the activity types.
	resp := c.Get("/suggestions")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var list struct {
		Groups []struct {
			Key         string `json:"key"`
			Suggestions []struct {
				ID int `json:"id"`
			} `json:"suggestions"`
		} `json:"groups"`
		Count         int              `json:"count"`
		ActivityTypes []map[string]any `json:"activity_types"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
	resp.Body.Close()
	assert.Equal(t, 3, list.Count)
	require.Len(t, list.Groups, 2)
	assert.Equal(t, "g2", list.Groups[0].Key)
	assert.Len(t, list.Groups[1].Suggestions, 2)
	assert.NotEmpty(t, list.ActivityTypes)

	// The page shows the count in the nav badge.
	page := c.Get("/plants")
	body, _ := io.ReadAll(page.Body)
	page.Body.Close()
	assert.Contains(t, string(body), `nav-suggestion-badge`)
	assert.Regexp(t, `nav-suggestion-badge"[^>]*>3<`, string(body))

	// Accept all of g1 with the defaults: Water, at the detected time, a note on the rise.
	resp = c.SessionPostJSON(t, "/suggestions/accept", csrf, map[string]any{"ids": []int{a, b}})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
	var typeID int
	var note, date string
	require.NoError(t, db.QueryRow(`SELECT activity_id, note, date FROM plant_activity WHERE plant_id = $1`, fix.PlantID).Scan(&typeID, &note, &date))
	assert.Equal(t, fix.WaterID, typeID)
	assert.Contains(t, note, "+16 points")
	assert.Contains(t, date, "2026-11-20")

	// Accepting them again is a 404; nothing more is logged.
	resp = c.SessionPostJSON(t, "/suggestions/accept", csrf, map[string]any{"ids": []int{a}})
	resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// Review: g2 as a Feed with a note, a time and a measurement.
	resp = c.SessionPostJSON(t, "/suggestions/accept", csrf, map[string]any{
		"ids": []int{c3}, "activity_id": fix.FeedID, "note": "Bloom A+B", "date": "2026-11-22T06:30:00",
		"measurements": []map[string]any{{"metric_id": fix.HeightID, "value": 42}},
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
	var feedNote string
	require.NoError(t, db.QueryRow(`SELECT note FROM plant_activity WHERE plant_id = $1 AND activity_id = $2`, plant2, fix.FeedID).Scan(&feedNote))
	assert.Equal(t, "Bloom A+B", feedNote)
	var measured float64
	require.NoError(t, db.QueryRow(`SELECT value FROM plant_measurements WHERE plant_id = $1`, plant2).Scan(&measured))
	assert.Equal(t, 42.0, measured)

	// Dismiss: a new one goes straight to dismissed.
	d := seedSuggestion(t, db, plant2, sensor, at.Add(96*time.Hour), "g3")
	resp = c.SessionPostJSON(t, "/suggestions/dismiss", csrf, map[string]any{"ids": []int{d}})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
	var status string
	require.NoError(t, db.QueryRow(`SELECT status FROM activity_suggestion WHERE id = $1`, d).Scan(&status))
	assert.Equal(t, "dismissed", status)
	var statuses []string
	rows, err := db.Query(`SELECT status FROM activity_suggestion ORDER BY id`)
	require.NoError(t, err)
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		statuses = append(statuses, s)
	}
	rows.Close()
	assert.Equal(t, []string{"accepted", "accepted", "accepted", "dismissed"}, statuses)
}

func TestSuggestions_GuestsCantSeeOrAct(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	c := server.NewClient(t)
	for _, req := range []func() *http.Response{
		func() *http.Response { return c.Get("/suggestions") },
		func() *http.Response {
			return c.SessionPostJSON(t, "/suggestions/accept", "", map[string]any{"ids": []int{1}})
		},
		func() *http.Response {
			return c.SessionPostJSON(t, "/suggestions/dismiss", "", map[string]any{"ids": []int{1}})
		},
	} {
		resp := req()
		resp.Body.Close()
		assert.NotEqual(t, http.StatusOK, resp.StatusCode)
	}
}

func TestWatering_CalendarShowsPendingSuggestions(t *testing.T) {
	t.Parallel()
	f := newWateringFixture(t)
	ctx := context.Background()
	at := wateringNow.Add(-3 * time.Hour)
	id := seedSuggestion(t, f.db, f.plant, f.sensor, at, "g1")
	day := chrono.DateOf(at, time.UTC)

	events, err := f.svc.Activities.Calendar(ctx, service.CalendarFilter{From: day, To: day, Suggestions: true})
	require.NoError(t, err)
	var found *service.CalendarEvent
	for i := range events {
		if events[i].Kind == service.CalendarSuggestion {
			found = &events[i]
		}
	}
	require.NotNil(t, found, "a pending suggestion is on its day")
	assert.Equal(t, id, found.Suggestion.ID)
	assert.Equal(t, f.plant, found.Plant.ID)

	// Not asked for (guests), or another zone: not there.
	events, err = f.svc.Activities.Calendar(ctx, service.CalendarFilter{From: day, To: day})
	require.NoError(t, err)
	for _, e := range events {
		assert.NotEqual(t, service.CalendarSuggestion, e.Kind)
	}
	other := testutil.SeedZone(t, f.db, "Elsewhere")
	events, err = f.svc.Activities.Calendar(ctx, service.CalendarFilter{From: day, To: day, ZoneID: other, Suggestions: true})
	require.NoError(t, err)
	assert.Empty(t, events)

	// Once accepted it's an activity, not a suggestion.
	_, err = f.svc.Watering.Accept(ctx, []int{id}, service.AcceptInput{})
	require.NoError(t, err)
	events, err = f.svc.Activities.Calendar(ctx, service.CalendarFilter{From: day, To: day, Suggestions: true})
	require.NoError(t, err)
	kinds := map[service.CalendarKind]int{}
	for _, e := range events {
		kinds[e.Kind]++
	}
	assert.Equal(t, 0, kinds[service.CalendarSuggestion])
	assert.Equal(t, 1, kinds[service.CalendarActivity])
}

func TestWatering_PreviewCountsWhatAThresholdWouldFind(t *testing.T) {
	t.Parallel()
	f := newWateringFixture(t)
	ctx := context.Background()
	_, other := f.growingPlantWithProbe(t, "Plant 2", "Soil.2")
	riseAt := wateringNow.Add(-3 * time.Hour)
	f.readings(t, f.sensor, riseAt, 20)                        // big
	f.readings(t, other, riseAt.Add(10*time.Minute), 6)        // small
	testutil.SeedActivity(t, f.db, f.plant, f.waterID, riseAt) // already logged

	p, err := f.svc.Watering.Preview(ctx, 8, 30)
	require.NoError(t, err)
	assert.Equal(t, service.WateringPreview{Days: 30, MinRise: 8, Rises: 1, Suggestions: 1, Plants: 1, Logged: 1}, p)

	p, err = f.svc.Watering.Preview(ctx, 5, 30)
	require.NoError(t, err)
	assert.Equal(t, 2, p.Rises)
	assert.Equal(t, 1, p.Suggestions, "watered within half an hour: one suggestion")
	assert.Equal(t, 2, p.Plants)
}

func TestWatering_PlantSwitchAndPreviewOverHTTP(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	fix := seedActivityHTTP(t, db)
	testutil.SeedAdmin(t, db, "w-pw")
	c := server.LoginAsAdmin(t, "w-pw")
	csrf := c.FetchMetaCSRFToken("/")

	resp := c.SessionPostJSON(t, fmt.Sprintf("/plants/%d/watering-detection", fix.PlantID), csrf, map[string]any{"enabled": false})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
	var on int
	require.NoError(t, db.QueryRow(`SELECT detect_watering FROM plant WHERE id = $1`, fix.PlantID).Scan(&on))
	assert.Equal(t, 0, on)

	resp = c.SessionPostJSON(t, "/plants/99999/watering-detection", csrf, map[string]any{"enabled": true})
	resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	resp = c.Get("/settings/watering/preview?min_rise=8")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
	resp = c.Get("/settings/watering/preview?min_rise=7")
	resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

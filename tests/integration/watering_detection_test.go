package integration

import (
	"context"
	"database/sql"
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

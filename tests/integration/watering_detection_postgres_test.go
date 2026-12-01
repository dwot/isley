//go:build integration_postgres

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/tests/testutil"
)

// TestPostgres_WateringDetection runs the suggestion lifecycle on Postgres:
// the scan's SQL compares stored timestamps and boolean activity flags,
// which the SQLite tests can't vouch for.
func TestPostgres_WateringDetection(t *testing.T) {
	t.Parallel()
	f := newWateringFixtureOn(t, testutil.NewTestPostgresDB(t))
	ctx := context.Background()
	other, otherSensor := f.growingPlantWithProbe(t, "Plant 2", "SoilEC.1.Moisture")
	riseAt := wateringNow.Add(-3 * time.Hour)
	f.readings(t, f.sensor, riseAt, 20)
	f.readings(t, otherSensor, riseAt.Add(10*time.Minute), 15)

	res, err := f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, res.Created)
	got := pending(t, f.svc)
	require.Len(t, got, 2)
	assert.Equal(t, got[0].GroupKey, got[1].GroupKey)

	// No duplicates on the next scan.
	f.clock.Advance(10 * time.Minute)
	res, err = f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	assert.Zero(t, res.Created)

	// A later log resolves one; an old pending one expires.
	testutil.SeedActivity(t, f.db, other, f.waterID, riseAt.Add(2*time.Hour))
	_, err = f.db.Exec(`INSERT INTO activity_suggestion (plant_id, sensor_id, detected_at, before_value, after_value, group_key)
		VALUES ($1, $2, $3, 20, 40, 'old')`, f.plant, f.sensor, wateringNow.Add(-8*24*time.Hour).Format("2006-01-02 15:04:05"))
	require.NoError(t, err)
	res, err = f.svc.Watering.Scan(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Matched)
	assert.Equal(t, 1, res.Expired)
	got = pending(t, f.svc)
	require.Len(t, got, 1)
	assert.Equal(t, f.plant, got[0].Plant.ID)

	require.NoError(t, f.svc.Watering.SetPlantDetection(ctx, f.plant, false))
	require.NoError(t, f.svc.Plants.Delete(ctx, f.plant))
	var n int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM activity_suggestion WHERE plant_id = $1`, f.plant).Scan(&n))
	assert.Zero(t, n)
}

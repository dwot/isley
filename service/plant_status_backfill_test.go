package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/service"
	"isley/tests/testutil"
)

// The plant timeline lets a plant created in a later stage (Veg, say) gain
// its earlier stages afterwards: it POSTs /plant/status with a date before
// the existing entries. That only works if such an entry leaves the current
// status alone, which is the entry with the latest date, and sorts into
// the history in date order.
func TestPlants_BackfilledEarlierStatusKeepsCurrentStatus(t *testing.T) {
	t.Parallel()
	db := testutil.NewTestDB(t)
	svc := plantServices(t, db, service.SQLite)
	ctx := context.Background()

	strain := testutil.SeedStrain(t, db, testutil.SeedBreeder(t, db, "Breeder"), "Strain")
	veg := statusID(t, db, "Veg")
	germinating := statusID(t, db, "Germinating")
	seedling := statusID(t, db, "Seedling")

	vegAt := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	p, err := svc.Plants.Create(ctx, service.PlantInput{
		Name:     "Created in Veg",
		StrainID: strain,
		StatusID: veg,
		Start:    service.OnDay(day("2026-11-10")),
		StatusAt: &vegAt,
	})
	require.NoError(t, err)

	// Germinating goes in an hour before Veg, as the timeline places it
	// when only a later stage is logged.
	germinatingAt := vegAt.Add(-time.Hour)
	entry, changed, err := svc.Plants.ChangeStatus(ctx, p.ID, germinating, &germinatingAt)
	require.NoError(t, err)
	assert.True(t, changed, "an earlier stage with no entry is logged")
	assert.Equal(t, service.StatusGerminating, entry.Status)

	// Seedling goes halfway between Germinating and Veg.
	seedlingAt := germinatingAt.Add(vegAt.Sub(germinatingAt) / 2)
	_, changed, err = svc.Plants.ChangeStatus(ctx, p.ID, seedling, &seedlingAt)
	require.NoError(t, err)
	assert.True(t, changed)

	got, err := svc.Plants.Get(ctx, p.ID)
	require.NoError(t, err)
	require.NotNil(t, got.Status)
	assert.Equal(t, service.StatusVeg, got.Status.Status,
		"back-filling earlier stages must not change the current status")

	d, err := svc.Plants.Detail(ctx, p.ID, 0)
	require.NoError(t, err)
	var order []service.StatusName
	for _, e := range d.StatusHistory {
		order = append(order, e.Status)
	}
	assert.Equal(t, []service.StatusName{
		service.StatusGerminating, service.StatusSeedling, service.StatusVeg,
	}, order, "history is oldest first, whatever order the entries were logged in")
}

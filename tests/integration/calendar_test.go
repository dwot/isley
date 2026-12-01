package integration

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/handlers"
	"isley/tests/testutil"
)

func getCalendar(t *testing.T, c *testutil.Client, query string) (int, []handlers.CalendarEvent) {
	t.Helper()
	resp := c.Get("/activities/calendar?" + query)
	defer resp.Body.Close()
	var got struct {
		Events []handlers.CalendarEvent `json:"events"`
	}
	if resp.StatusCode == http.StatusOK {
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	}
	return resp.StatusCode, got.Events
}

func TestCalendar_EventsInRange(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	fix := seedActivityHTTP(t, db)

	_, err := db.Exec(`UPDATE plant SET start_dt = '2026-03-02' WHERE id = $1`, fix.PlantID)
	require.NoError(t, err)
	status := func(name, date string) {
		var id int
		require.NoError(t, db.QueryRow(`SELECT id FROM plant_status WHERE status = $1`, name).Scan(&id))
		_, err := db.Exec(`INSERT INTO plant_status_log (plant_id, status_id, date) VALUES ($1, $2, $3)`,
			fix.PlantID, id, date)
		require.NoError(t, err)
	}
	status("Seedling", "2026-03-02 12:00:00")
	status("Flower", "2026-03-10 12:00:00")
	status("Drying", "2026-03-20 12:00:00")
	status("Curing", "2026-03-27 12:00:00")
	inRange := testutil.SeedActivity(t, db, int(fix.PlantID), fix.WaterID, time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC))
	testutil.SeedActivity(t, db, int(fix.PlantID), fix.FeedID, time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC))

	testutil.SeedAdmin(t, db, "cal-pw")
	c := server.LoginAsAdmin(t, "cal-pw")

	code, events := getCalendar(t, c, "from=2026-03-01&to=2026-03-31")
	require.Equal(t, http.StatusOK, code)

	var kinds []string
	for _, e := range events {
		kinds = append(kinds, e.Kind+":"+e.Day+":"+e.Status)
	}
	assert.Equal(t, []string{
		"start:2026-03-02:",
		"status:2026-03-02:Seedling",
		"status:2026-03-10:Flower",
		"activity:2026-03-15:",
		"harvest:2026-03-20:Drying",
		"status:2026-03-27:Curing",
	}, kinds, "oldest first; only the first harvested status is the harvest; April's feed is out of range")

	for _, e := range events {
		if e.Kind == "activity" {
			require.NotNil(t, e.Activity)
			assert.Equal(t, uint(inRange), e.Activity.ID)
			assert.Equal(t, "Water", e.Activity.ActivityName)
			assert.NotNil(t, e.Activity.Measurements, "measurements are always a list, for the edit dialog")
		}
		assert.Equal(t, int(fix.PlantID), e.PlantID)
		assert.Equal(t, "Plant 1", e.PlantName)
	}
}

func TestCalendar_PlantFilter(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	fix := seedActivityHTTP(t, db)
	other := testutil.SeedPlant(t, db, "Plant 2", 1, 1)
	when := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	testutil.SeedActivity(t, db, int(fix.PlantID), fix.WaterID, when)
	testutil.SeedActivity(t, db, other, fix.WaterID, when)

	testutil.SeedAdmin(t, db, "cal-pw")
	c := server.LoginAsAdmin(t, "cal-pw")

	code, events := getCalendar(t, c, "from=2026-01-01&to=2026-01-31&plant_id="+strconv.Itoa(other))
	require.Equal(t, http.StatusOK, code)
	require.Len(t, events, 2, "Plant 2's start (2026-01-01) and its watering")
	for _, e := range events {
		assert.Equal(t, other, e.PlantID)
	}
}

func TestCalendar_RejectsBadRange(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	testutil.SeedAdmin(t, db, "cal-pw")
	c := server.LoginAsAdmin(t, "cal-pw")

	for _, q := range []string{
		"",                              // no range
		"from=2026-03-01",               // no end
		"from=2026-03-31&to=2026-03-01", // backwards
		"from=2026-01-01&to=2026-12-31", // too long
		"from=bogus&to=2026-03-01",
	} {
		code, _ := getCalendar(t, c, q)
		assert.Equal(t, http.StatusBadRequest, code, "query %q", q)
	}
}

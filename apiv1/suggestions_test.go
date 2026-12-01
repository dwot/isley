package apiv1_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/tests/testutil"
)

type suggestionRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type suggestionBody struct {
	ID         int           `json:"id"`
	Plant      suggestionRef `json:"plant"`
	Sensor     suggestionRef `json:"sensor"`
	DetectedAt string        `json:"detected_at"`
	Kind       string        `json:"kind"`
	BeforePct  float64       `json:"moisture_before_pct"`
	AfterPct   float64       `json:"moisture_after_pct"`
	RisePoints float64       `json:"rise_points"`
	Group      string        `json:"group"`
	Status     string        `json:"status"`
	ActivityID *int          `json:"activity_id"`
}

func TestSuggestions(t *testing.T) {
	t.Parallel()
	checkSuggestions(t, newFixture(t))
}

func checkSuggestions(t *testing.T, f fixture) {
	db := f.server.DB
	strain := testutil.SeedStrain(t, db, testutil.SeedBreeder(t, db, "B"), "S")
	zone := testutil.SeedZone(t, db, "Tent")
	a := testutil.SeedPlant(t, db, "A", strain, zone)
	b := testutil.SeedPlant(t, db, "B", strain, zone)
	probe := testutil.SeedSensor(t, db, "ecowitt", "gw", "Soil.1")
	var feed, height int
	require.NoError(t, db.QueryRow("SELECT id FROM activity WHERE name = 'Feed'").Scan(&feed))
	require.NoError(t, db.QueryRow("SELECT id FROM metric WHERE name = 'Height'").Scan(&height))
	suggest := func(plant int, wall, group string) int {
		t.Helper()
		var id int
		require.NoError(t, db.QueryRow(`INSERT INTO activity_suggestion (plant_id, sensor_id, detected_at, before_value, after_value, group_key)
			VALUES ($1, $2, $3, 28, 44, $4) RETURNING id`, plant, probe, ny(wall), group).Scan(&id))
		return id
	}
	s1 := suggest(a, "2026-11-10 05:00:00", "g1")
	s2 := suggest(b, "2026-11-10 05:10:00", "g1")
	s3 := suggest(b, "2026-11-08 19:30:00", "g2")
	s4 := suggest(a, "2026-11-07 09:00:00", "g3")

	read, write := f.key(t, "read"), f.key(t, "write")
	w := bearer(write)

	// Off until switched on in Settings.
	resp := f.cc.get("/instance", read)
	require.Equal(t, http.StatusOK, resp.StatusCode, "%s", resp.Body)
	inst := decode[map[string]any](t, resp.Body)
	assert.Equal(t, false, inst["features"].(map[string]any)["watering_detection"])
	mustExec(t, db, "INSERT INTO settings (name, value) VALUES ('watering_detection.enabled', '1')")
	resp = f.cc.get("/instance", read)
	assert.Equal(t, true, decode[map[string]any](t, resp.Body)["features"].(map[string]any)["watering_detection"])

	// Pending, newest first; by plant; paged.
	resp = f.cc.get("/suggestions", read)
	require.Equal(t, http.StatusOK, resp.StatusCode, "%s", resp.Body)
	list := decode[listBody[suggestionBody]](t, resp.Body)
	require.Len(t, list.Items, 4)
	assert.Equal(t, s2, list.Items[0].ID)
	got := list.Items[1]
	assert.Equal(t, s1, got.ID)
	assert.Equal(t, a, got.Plant.ID)
	assert.Equal(t, probe, got.Sensor.ID)
	assert.Equal(t, "2026-11-10T05:00:00-05:00", got.DetectedAt)
	assert.Equal(t, 16.0, got.RisePoints)
	assert.Equal(t, "g1", got.Group)
	assert.Equal(t, "pending", got.Status)
	assert.Nil(t, got.ActivityID)

	resp = f.cc.get("/suggestions?plant_id="+itoa(b), read)
	require.Equal(t, http.StatusOK, resp.StatusCode, "%s", resp.Body)
	assert.Len(t, decode[listBody[suggestionBody]](t, resp.Body).Items, 2)

	resp = f.cc.get("/suggestions?limit=3", read)
	require.Equal(t, http.StatusOK, resp.StatusCode, "%s", resp.Body)
	page := decode[listBody[suggestionBody]](t, resp.Body)
	require.Len(t, page.Items, 3)
	require.NotNil(t, page.NextCursor)
	resp = f.cc.get("/suggestions?limit=3&cursor="+*page.NextCursor, read)
	assert.Len(t, decode[listBody[suggestionBody]](t, resp.Body).Items, 1)

	resp = f.cc.get("/suggestions?status=soon", read)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, "%s", resp.Body)
	assert.Contains(t, requireErrorEnvelope(t, resp.Body).Error.Details["fields"], "status")

	// Reading needs no write scope; acting does.
	resp = f.cc.do(http.MethodPost, "/suggestions/accept", bearer(read), []byte(`{"ids":[`+itoa(s1)+`]}`))
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "%s", resp.Body)

	// Accept the g1 pair with the defaults: Water, at the detected time.
	resp = f.cc.do(http.MethodPost, "/suggestions/accept", w, []byte(`{"ids":[`+itoa(s1)+`,`+itoa(s2)+`]}`))
	require.Equal(t, http.StatusCreated, resp.StatusCode, "%s", resp.Body)
	acts := decode[listBody[activityBody]](t, resp.Body)
	require.Len(t, acts.Items, 2)
	assert.Equal(t, "Water", acts.Items[0].ActivityType.Name)
	assert.Equal(t, "2026-11-10T05:00:00-05:00", acts.Items[0].At)
	assert.Contains(t, acts.Items[0].Note, "+16 points")

	// Again: 404, all or nothing.
	resp = f.cc.do(http.MethodPost, "/suggestions/accept", w, []byte(`{"ids":[`+itoa(s3)+`,`+itoa(s1)+`]}`))
	require.Equal(t, http.StatusNotFound, resp.StatusCode, "%s", resp.Body)

	// g2 as a feed with a time, a note and a measurement.
	resp = f.cc.do(http.MethodPost, "/suggestions/accept", w, []byte(`{"ids":[`+itoa(s3)+`],"activity_type_id":`+itoa(feed)+
		`,"note":"Bloom A+B","at":"2026-11-08T19:45","measurements":[{"metric_id":`+itoa(height)+`,"value":40}]}`))
	require.Equal(t, http.StatusCreated, resp.StatusCode, "%s", resp.Body)
	fed := decode[listBody[activityBody]](t, resp.Body).Items[0]
	assert.Equal(t, "Feed", fed.ActivityType.Name)
	assert.Equal(t, "Bloom A+B", fed.Note)
	assert.Equal(t, "2026-11-08T19:45:00-05:00", fed.At)
	require.Len(t, fed.Measurements, 1)

	resp = f.cc.do(http.MethodPost, "/suggestions/accept", w, []byte(`{"ids":[]}`))
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, "%s", resp.Body)
	resp = f.cc.do(http.MethodPost, "/suggestions/accept", w, []byte(`{"ids":[`+itoa(s4)+`],"at":"someday"}`))
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, "%s", resp.Body)

	// Dismiss the last one; dismissing it again is a 404.
	resp = f.cc.do(http.MethodPost, "/suggestions/dismiss", w, []byte(`{"ids":[`+itoa(s4)+`]}`))
	require.Equal(t, http.StatusOK, resp.StatusCode, "%s", resp.Body)
	dismissed := decode[listBody[suggestionBody]](t, resp.Body)
	require.Len(t, dismissed.Items, 1)
	assert.Equal(t, "dismissed", dismissed.Items[0].Status)
	resp = f.cc.do(http.MethodPost, "/suggestions/dismiss", w, []byte(`{"ids":[`+itoa(s4)+`]}`))
	require.Equal(t, http.StatusNotFound, resp.StatusCode, "%s", resp.Body)

	// Nothing pending; all of them, with the activities that took them.
	resp = f.cc.get("/suggestions", read)
	assert.Empty(t, decode[listBody[suggestionBody]](t, resp.Body).Items)
	resp = f.cc.get("/suggestions?status=all", read)
	all := decode[listBody[suggestionBody]](t, resp.Body).Items
	require.Len(t, all, 4)
	for _, s := range all {
		if s.Status == "accepted" {
			assert.NotNil(t, s.ActivityID)
		}
	}
}

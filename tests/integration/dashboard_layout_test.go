package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/service"
	"isley/tests/testutil"
)

type layoutResponse struct {
	Layout service.DashboardLayout `json:"layout"`
	Saved  bool                    `json:"saved"`
	Fields map[string]string       `json:"fields"`
}

func decodeLayout(t *testing.T, resp *http.Response) layoutResponse {
	t.Helper()
	defer resp.Body.Close()
	var out layoutResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	return out
}

func TestDashboardLayout_DefaultSaveReset(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	testutil.SeedAdmin(t, db, "dash-pw")
	c := server.LoginAsAdmin(t, "dash-pw")
	csrf := c.FetchMetaCSRFToken("/")

	// Nothing saved: the default, today's dashboard.
	resp := c.Get("/dashboard/layout")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decodeLayout(t, resp)
	assert.False(t, got.Saved)
	assert.Equal(t, service.DefaultDashboardLayout(), got.Layout)

	// Save a rearranged layout; it comes back, and the page embeds it.
	layout := service.DashboardLayout{Version: 1, Widgets: []service.DashboardWidget{
		{ID: "zones", Type: "zones", Width: 12},
		{ID: "cal", Type: "calendar", Width: 6},
		{ID: "sum", Type: "summary", Width: 6},
	}}
	resp = c.SessionPutJSON(t, "/dashboard/layout", csrf, layout)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	got = decodeLayout(t, c.Get("/dashboard/layout"))
	assert.True(t, got.Saved)
	assert.Equal(t, layout, got.Layout)

	page := c.Get("/")
	body, _ := io.ReadAll(page.Body)
	page.Body.Close()
	assert.Contains(t, string(body), `&#34;id&#34;:&#34;cal&#34;`, "the dashboard page embeds the saved layout")

	// Reset: back to the default.
	resp = c.SessionDelete(t, "/dashboard/layout", csrf)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
	got = decodeLayout(t, c.Get("/dashboard/layout"))
	assert.False(t, got.Saved)
	assert.Equal(t, service.DefaultDashboardLayout(), got.Layout)
}

func TestDashboardLayout_RejectsBadLayouts(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	testutil.SeedAdmin(t, db, "dash-pw")
	c := server.LoginAsAdmin(t, "dash-pw")
	csrf := c.FetchMetaCSRFToken("/")

	bad := service.DashboardLayout{Version: 1, Widgets: []service.DashboardWidget{
		{ID: "a", Type: "summary", Width: 5},                                  // width
		{ID: "a", Type: "calendar", Width: 12},                                // duplicate id
		{ID: "b", Type: "weather", Width: 12},                                 // unknown type
		{ID: "c d", Type: "zones", Width: 12},                                 // id shape
		{ID: "e", Type: "zones", Width: 12, Variant: "tiny"},                  // variant
		{ID: "f", Type: "zones", Width: 12, Settings: map[string]any{"x": 1}}, // setting
	}}
	resp := c.SessionPutJSON(t, "/dashboard/layout", csrf, bad)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	got := decodeLayout(t, resp)
	for _, field := range []string{
		"widgets[0].width", "widgets[1].id", "widgets[2].type", "widgets[3].id",
		"widgets[4].variant", "widgets[5].settings.x",
	} {
		assert.Contains(t, got.Fields, field)
	}

	tooMany := service.DashboardLayout{Version: 1}
	for i := 0; i <= service.DashboardMaxWidgets; i++ {
		tooMany.Widgets = append(tooMany.Widgets, service.DashboardWidget{ID: fmt.Sprintf("w%d", i), Type: "summary", Width: 12})
	}
	resp = c.SessionPutJSON(t, "/dashboard/layout", csrf, tooMany)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Contains(t, decodeLayout(t, resp).Fields, "widgets")

	resp = c.SessionPutJSON(t, "/dashboard/layout", csrf, service.DashboardLayout{Version: 2})
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Contains(t, decodeLayout(t, resp).Fields, "version")

	// Nothing was saved along the way.
	assert.False(t, decodeLayout(t, c.Get("/dashboard/layout")).Saved)
}

func TestDashboardLayout_UnreadableSavedLayoutFallsBack(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	_, err := db.Exec(`INSERT INTO settings (name, value) VALUES ($1, $2)`, service.DashboardLayoutSetting, `{"version":9,"widgets":[]}`)
	require.NoError(t, err)

	testutil.SeedAdmin(t, db, "dash-pw")
	c := server.LoginAsAdmin(t, "dash-pw")
	got := decodeLayout(t, c.Get("/dashboard/layout"))
	assert.False(t, got.Saved)
	assert.Equal(t, service.DefaultDashboardLayout(), got.Layout)

	page := c.Get("/")
	page.Body.Close()
	assert.Equal(t, http.StatusOK, page.StatusCode, "the dashboard still draws")
}

func TestDashboardLayout_WritesNeedLogin(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	c := server.NewClient(t)

	resp := c.SessionPutJSON(t, "/dashboard/layout", "", service.DefaultDashboardLayout())
	resp.Body.Close()
	assert.NotEqual(t, http.StatusOK, resp.StatusCode)

	resp = c.SessionDelete(t, "/dashboard/layout", "")
	resp.Body.Close()
	assert.NotEqual(t, http.StatusOK, resp.StatusCode)

	var n int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM settings WHERE name = $1`, service.DashboardLayoutSetting).Scan(&n))
	assert.Zero(t, n)
}

func TestDashboardLayout_WidgetSettings(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	testutil.SeedAdmin(t, db, "dash-pw")
	c := server.LoginAsAdmin(t, "dash-pw")
	csrf := c.FetchMetaCSRFToken("/")

	good := service.DashboardLayout{Version: 1, Widgets: []service.DashboardWidget{
		{ID: "p", Type: "plants", Variant: "table", Width: 6, Settings: map[string]any{"zone_id": 2}},
		{ID: "s", Type: "sensors", Variant: "sparkline", Width: 6, Settings: map[string]any{"sensor_ids": []int{3, 4}, "range": "7d"}},
		{ID: "z", Type: "zones", Width: 12, Settings: map[string]any{"zone_id": 1}},
		{ID: "c", Type: "calendar", Width: 4, Settings: map[string]any{"zone_id": 1}},
	}}
	resp := c.SessionPutJSON(t, "/dashboard/layout", csrf, good)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
	got := decodeLayout(t, c.Get("/dashboard/layout"))
	require.Len(t, got.Layout.Widgets, 4)
	assert.Equal(t, "table", got.Layout.Widgets[0].Variant)
	assert.Equal(t, "7d", got.Layout.Widgets[1].Settings["range"])

	bad := service.DashboardLayout{Version: 1, Widgets: []service.DashboardWidget{
		{ID: "a", Type: "plants", Width: 6, Settings: map[string]any{"zone_id": 0}},
		{ID: "b", Type: "plants", Width: 6, Settings: map[string]any{"zone_id": 1.5}},
		{ID: "c", Type: "sensors", Width: 6, Settings: map[string]any{"sensor_ids": []int{3, 3}}},
		{ID: "d", Type: "sensors", Width: 6, Settings: map[string]any{"sensor_ids": "3,4"}},
		{ID: "e", Type: "sensors", Width: 6, Settings: map[string]any{"range": "1y"}},
		{ID: "f", Type: "summary", Width: 6, Settings: map[string]any{"zone_id": 1}},
	}}
	resp = c.SessionPutJSON(t, "/dashboard/layout", csrf, bad)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	fields := decodeLayout(t, resp).Fields
	for _, f := range []string{
		"widgets[0].settings.zone_id", "widgets[1].settings.zone_id", "widgets[2].settings.sensor_ids",
		"widgets[3].settings.sensor_ids", "widgets[4].settings.range", "widgets[5].settings.zone_id",
	} {
		assert.Contains(t, fields, f)
	}
}

func TestSensorSparklines(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	sensorID := testutil.SeedSensor(t, db, "ecowitt", "gw", "Soil.1")
	now := time.Now().UTC()
	for i, v := range []float64{30, 32, 50} {
		_, err := db.Exec(`INSERT INTO sensor_data (sensor_id, value, create_dt) VALUES ($1, $2, $3)`,
			sensorID, v, now.Add(time.Duration(i-3)*time.Hour).Format("2006-01-02 15:04:05"))
		require.NoError(t, err)
	}
	testutil.SeedAdmin(t, db, "dash-pw")
	c := server.LoginAsAdmin(t, "dash-pw")

	resp := c.Get(fmt.Sprintf("/sensors/sparklines?ids=%d,99999&hours=24", sensorID))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var got struct {
		Sensors map[string][][2]float64 `json:"sensors"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	resp.Body.Close()
	points := got.Sensors[fmt.Sprint(sensorID)]
	require.Len(t, points, 3, "one bucket per reading here")
	assert.Equal(t, 30.0, points[0][1])
	assert.Equal(t, 50.0, points[2][1])
	assert.NotContains(t, got.Sensors, "99999", "unknown sensors are left out")

	resp = c.Get(fmt.Sprintf("/sensors/sparklines?ids=%d&hours=6&points=300", sensorID))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	for _, q := range []string{"", "ids=x", fmt.Sprintf("ids=%d&hours=0", sensorID), fmt.Sprintf("ids=%d&hours=500", sensorID),
		fmt.Sprintf("ids=%d&points=5", sensorID), fmt.Sprintf("ids=%d&points=301", sensorID)} {
		resp := c.Get("/sensors/sparklines?" + q)
		resp.Body.Close()
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, q)
	}
}

func TestDashboardLayout_Step5Widgets(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	testutil.SeedAdmin(t, db, "dash-pw")
	c := server.LoginAsAdmin(t, "dash-pw")
	csrf := c.FetchMetaCSRFToken("/")

	good := service.DashboardLayout{Version: 1, Widgets: []service.DashboardWidget{
		{ID: "g", Type: "graph", Width: 8, Settings: map[string]any{"sensor_ids": []int{1, 2}, "range": "6h"}},
		{ID: "a", Type: "activity", Variant: "table", Width: 4, Settings: map[string]any{"count": "20"}},
		{ID: "n", Type: "attention", Width: 6, Settings: map[string]any{"water_days": "2", "feed_days": "7"}},
		{ID: "p", Type: "progress", Variant: "table", Width: 6},
		{ID: "w", Type: "calendar", Variant: "week", Width: 6},
		{ID: "l", Type: "calendar", Variant: "agenda", Width: 6},
	}}
	resp := c.SessionPutJSON(t, "/dashboard/layout", csrf, good)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()

	bad := service.DashboardLayout{Version: 1, Widgets: []service.DashboardWidget{
		{ID: "g", Type: "graph", Width: 8, Settings: map[string]any{"sensor_ids": []int{1, 2, 3, 4, 5, 6, 7, 8, 9}}},
		{ID: "a", Type: "activity", Width: 4, Settings: map[string]any{"count": "500"}},
		{ID: "n", Type: "attention", Width: 6, Settings: map[string]any{"water_days": 3}},
		{ID: "p", Type: "progress", Variant: "pie", Width: 6},
	}}
	resp = c.SessionPutJSON(t, "/dashboard/layout", csrf, bad)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	fields := decodeLayout(t, resp).Fields
	for _, f := range []string{"widgets[0].settings.sensor_ids", "widgets[1].settings.count", "widgets[2].settings.water_days", "widgets[3].variant"} {
		assert.Contains(t, fields, f)
	}
}

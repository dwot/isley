package handlers_test

// HTTP-layer tests for the 13 endpoints declared in handlers/settings.go.
// Phase 4b of docs/TEST_PLAN.md: each endpoint gets at least one happy
// path plus explicit auth/validation coverage. After Phase 2 of
// TEST_PLAN_2.md the handlers mutate a per-engine *config.Store rather
// than process globals, so these tests are now intrinsically isolated;
// no cross-test order coupling exists to assert around.
//
// Routes covered (all on the api-protected group):
//
//   POST   /settings                    → SaveSettings
//   GET    /settings/logs               → GetLogs
//   GET    /settings/logs/download      → DownloadLogs
//   POST   /zones                       → AddZoneHandler
//   PUT    /zones/:id                   → UpdateZoneHandler
//   DELETE /zones/:id                   → DeleteZoneHandler
//   POST   /metrics                     → AddMetricHandler
//   PUT    /metrics/:id                 → UpdateMetricHandler
//   DELETE /metrics/:id                 → DeleteMetricHandler
//   POST   /activities                  → AddActivityHandler
//   PUT    /activities/:id              → UpdateActivityHandler
//   DELETE /activities/:id              → DeleteActivityHandler

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/config"
	"isley/handlers"
	"isley/tests/testutil"
)

// pngFixture returns the bytes of a 1×1 PNG, for the tests that upload an
// image (theme logos).
func pngFixture(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, image.White)
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

// ---------------------------------------------------------------------------
// Auth gating (table-driven — every endpoint rejects unauthenticated)
// ---------------------------------------------------------------------------

func TestSettingsHTTP_AuthGating(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	cases := []struct {
		method, path string
	}{
		{http.MethodPost, "/settings"},
		{http.MethodGet, "/settings/logs"},
		{http.MethodGet, "/settings/logs/download"},
		{http.MethodPost, "/zones"},
		{http.MethodPut, "/zones/1"},
		{http.MethodDelete, "/zones/1"},
		{http.MethodPost, "/metrics"},
		{http.MethodPut, "/metrics/1"},
		{http.MethodDelete, "/metrics/1"},
		{http.MethodPost, "/activities"},
		{http.MethodPut, "/activities/1"},
		{http.MethodDelete, "/activities/1"},
	}

	c := server.NewClient(t)
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req, err := http.NewRequest(tc.method, c.BaseURL+tc.path, nil)
			require.NoError(t, err)
			resp, err := c.Do(req)
			require.NoError(t, err)
			defer testutil.DrainAndClose(resp)
			assert.Containsf(t,
				[]int{http.StatusUnauthorized, http.StatusForbidden},
				resp.StatusCode,
				"%s %s should be rejected (got %d)", tc.method, tc.path, resp.StatusCode)
		})
	}
}

// ---------------------------------------------------------------------------
// SaveSettings (POST /settings)
// ---------------------------------------------------------------------------

func TestSettingsHTTP_SaveSettings_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "save-settings-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	body := testutil.JSONBody(t, map[string]interface{}{
		"polling_interval":      "60",
		"stream_grab_interval":  "30000",
		"sensor_retention_days": "90",
		"log_level":             "info",
		"timezone":              "America/Los_Angeles",
		"weight_unit":           "oz",
		"guest_mode":            false,
	})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/settings", apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// DB-level: each persisted key should now be readable.
	for _, k := range []string{"polling_interval", "stream_grab_interval", "sensor_retention_days", "log_level", "timezone", "weight_unit"} {
		var v string
		err := db.QueryRow(`SELECT value FROM settings WHERE name = $1`, k).Scan(&v)
		require.NoErrorf(t, err, "setting %q must be persisted", k)
		assert.NotEmptyf(t, v, "setting %q should not be empty after save", k)
	}
}

// The day limits and the feeding switch reach the pages that use them; a
// save without the limits keeps them, and a bad one saves nothing.
func TestSettingsHTTP_SaveSettings_PlantCare(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	store := config.NewStore()
	server := testutil.NewTestServer(t, db, testutil.WithConfigStore(store), testutil.WithGuestMode())

	const apiKey = "save-care-key"
	testutil.SeedAPIKey(t, db, apiKey)
	c := server.NewClient(t)

	save := func(body map[string]interface{}) int {
		resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/settings", apiKey, testutil.JSONBody(t, body), "application/json"))
		require.NoError(t, err)
		defer testutil.DrainAndClose(resp)
		return resp.StatusCode
	}
	assertPages := func(want string) {
		t.Helper()
		for _, path := range []string{"/", "/plants"} {
			resp := c.Get(path)
			page, err := io.ReadAll(resp.Body)
			testutil.DrainAndClose(resp)
			require.NoError(t, err)
			assert.Contains(t, string(page), want, path)
		}
	}

	assertPages(`data-water-after="3" data-feed-after="5"`)

	require.Equal(t, http.StatusOK, save(map[string]interface{}{
		"water_after_days": "2", "feed_after_days": "7", "feeding_counts_as_watering": true,
	}))
	assertPages(`data-water-after="2" data-feed-after="7"`)
	assert.Equal(t, 1, store.FeedingCountsAsWatering())
	got := handlers.GetSettings(db)
	assert.Equal(t, 2, got.WaterAfterDays)
	assert.Equal(t, 7, got.FeedAfterDays)
	assert.True(t, got.FeedingCountsAsWatering)

	for _, bad := range []string{"0", "-1", "8", "soon"} {
		assert.Equal(t, http.StatusBadRequest, save(map[string]interface{}{"water_after_days": bad}), bad)
	}
	assert.Equal(t, 1, store.FeedingCountsAsWatering(), "a rejected save changes nothing")

	require.Equal(t, http.StatusOK, save(map[string]interface{}{}))
	assertPages(`data-water-after="2" data-feed-after="7"`)
	assert.Equal(t, 0, store.FeedingCountsAsWatering())
}

func TestSettingsHTTP_SaveSettings_RejectsMalformedJSON(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "save-bad-json-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	body := bytes.NewBufferString(`{"polling_interval": ` /* no closing brace */)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/settings", apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// ---------------------------------------------------------------------------
// SaveTheme (POST /settings/theme)
// ---------------------------------------------------------------------------

// The saved theme is the one the next page is rendered with.
func TestSettingsHTTP_SaveTheme_PagesRenderIt(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "save-theme-key"
	testutil.SeedAPIKey(t, db, apiKey)
	c := server.NewClient(t)

	loginPage := func() string {
		resp := c.Get("/login")
		defer testutil.DrainAndClose(resp)
		page, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return string(page)
	}
	assert.Contains(t, loginPage(), `data-theme="classic"`)

	body := testutil.JSONBody(t, map[string]interface{}{"theme": "walnut"})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/settings/theme", apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	page := loginPage()
	assert.Contains(t, page, `data-theme="walnut"`)
	assert.Contains(t, page, `/static/css/themes/walnut.css`)
}

// A theme the build does not have is saved (its shape is fine) but pages
// fall back to Classic.
func TestSettingsHTTP_SaveTheme_UnknownFallsBack(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "save-theme-unknown-key"
	testutil.SeedAPIKey(t, db, apiKey)
	c := server.NewClient(t)

	body := testutil.JSONBody(t, map[string]interface{}{"theme": "no-such-theme"})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/settings/theme", apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	page := c.Get("/login")
	defer testutil.DrainAndClose(page)
	html, err := io.ReadAll(page.Body)
	require.NoError(t, err)
	assert.Contains(t, string(html), `data-theme="classic"`)
}

func TestSettingsHTTP_SaveTheme_RejectsBadID(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "save-theme-bad-key"
	testutil.SeedAPIKey(t, db, apiKey)
	c := server.NewClient(t)

	for _, bad := range []string{"", "Forest", `x" onload="y`, "../etc"} {
		body := testutil.JSONBody(t, map[string]interface{}{"theme": bad})
		resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/settings/theme", apiKey, body, "application/json"))
		require.NoError(t, err)
		assert.Equalf(t, http.StatusBadRequest, resp.StatusCode, "theme %q", bad)
		testutil.DrainAndClose(resp)
	}
}

// ---------------------------------------------------------------------------
// AddZoneHandler / UpdateZoneHandler / DeleteZoneHandler
// ---------------------------------------------------------------------------

func TestSettingsHTTP_AddZone_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addzone-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	body := testutil.JSONBody(t, map[string]string{"zone_name": "Tent A"})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/zones", apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var got struct {
		ID int `json:"id"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Greater(t, got.ID, 0)

	var name string
	require.NoError(t, db.QueryRow(`SELECT name FROM zones WHERE id = $1`, got.ID).Scan(&name))
	assert.Equal(t, "Tent A", name)
}

func TestSettingsHTTP_AddZone_RejectsBlankName(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addzone-blank-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	body := testutil.JSONBody(t, map[string]string{"zone_name": ""})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/zones", apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestSettingsHTTP_UpdateZone_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "updzone-key"
	testutil.SeedAPIKey(t, db, apiKey)

	res, err := db.Exec(`INSERT INTO zones (name) VALUES ('Old')`)
	require.NoError(t, err)
	zoneID, _ := res.LastInsertId()

	c := server.NewClient(t)
	body := testutil.JSONBody(t, map[string]string{"zone_name": "New"})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPut, c.BaseURL+"/zones/"+strconv.FormatInt(zoneID, 10), apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var name string
	require.NoError(t, db.QueryRow(`SELECT name FROM zones WHERE id = $1`, zoneID).Scan(&name))
	assert.Equal(t, "New", name)
}

// The settings form sends every field, and null clears one.
func TestSettingsHTTP_UpdateZone_Lights(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "updzone-lights-key"
	testutil.SeedAPIKey(t, db, apiKey)
	zoneID := testutil.SeedZone(t, db, "Tent")

	c := server.NewClient(t)
	put := func(body map[string]any) int {
		body["zone_name"] = "Tent"
		resp, err := c.Do(testutil.APIReq(t, http.MethodPut, c.BaseURL+"/zones/"+strconv.Itoa(zoneID), apiKey, testutil.JSONBody(t, body), "application/json"))
		require.NoError(t, err)
		defer testutil.DrainAndClose(resp)
		return resp.StatusCode
	}
	stored := func() (on, off sql.NullString, dark sql.NullFloat64) {
		require.NoError(t, db.QueryRow(`SELECT lights_on, lights_off, leaf_temp_offset_dark FROM zones WHERE id = $1`, zoneID).Scan(&on, &off, &dark))
		return on, off, dark
	}

	require.Equal(t, http.StatusOK, put(map[string]any{"lights_on": "18:00", "lights_off": "12:00", "leaf_temp_offset_dark": 0}))
	on, off, dark := stored()
	assert.Equal(t, "18:00", on.String)
	assert.Equal(t, "12:00", off.String)
	assert.True(t, dark.Valid, "0 is an offset, not unset")

	assert.Equal(t, http.StatusBadRequest, put(map[string]any{"lights_on": "18:00", "lights_off": nil}))

	require.Equal(t, http.StatusOK, put(map[string]any{"lights_on": nil, "lights_off": nil, "leaf_temp_offset_dark": nil}))
	on, off, dark = stored()
	assert.False(t, on.Valid || off.Valid || dark.Valid)
}

func TestSettingsHTTP_UpdateZone_RejectsBlankName(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "updzone-blank-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	body := testutil.JSONBody(t, map[string]string{"zone_name": ""})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPut, c.BaseURL+"/zones/1", apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestSettingsHTTP_DeleteZone_RemovesRow(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "delzone-key"
	testutil.SeedAPIKey(t, db, apiKey)

	res, err := db.Exec(`INSERT INTO zones (name) VALUES ('Doomed')`)
	require.NoError(t, err)
	zoneID, _ := res.LastInsertId()

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodDelete, c.BaseURL+"/zones/"+strconv.FormatInt(zoneID, 10), apiKey, nil, ""))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var n int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM zones WHERE id = $1`, zoneID).Scan(&n))
	assert.Zero(t, n, "zone row should be gone")
}

// ---------------------------------------------------------------------------
// AddMetricHandler / UpdateMetricHandler / DeleteMetricHandler
// ---------------------------------------------------------------------------

func TestSettingsHTTP_AddMetric_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addmet-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	body := testutil.JSONBody(t, map[string]string{"metric_name": "pH", "metric_unit": ""})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/metrics", apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestSettingsHTTP_AddMetric_RejectsBlankName(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addmet-blank-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	body := testutil.JSONBody(t, map[string]string{"metric_name": "", "metric_unit": "in"})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/metrics", apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestSettingsHTTP_UpdateMetric_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "updmet-key"
	testutil.SeedAPIKey(t, db, apiKey)

	res, err := db.Exec(`INSERT INTO metric (name, unit, lock) VALUES ('Old', 'cm', 0)`)
	require.NoError(t, err)
	id, _ := res.LastInsertId()

	c := server.NewClient(t)
	body := testutil.JSONBody(t, map[string]string{"metric_name": "Renamed", "metric_unit": "in"})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPut, c.BaseURL+"/metrics/"+strconv.FormatInt(id, 10), apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var name, unit string
	require.NoError(t, db.QueryRow(`SELECT name, unit FROM metric WHERE id = $1`, id).Scan(&name, &unit))
	assert.Equal(t, "Renamed", name)
	assert.Equal(t, "in", unit)
}

// TestSettingsHTTP_DeleteMetric_RejectsLocked verifies a metric whose
// lock=true bit is set cannot be deleted (the only branch in the handler
// that returns 400). The default seeded "Height" metric is locked.
func TestSettingsHTTP_DeleteMetric_RejectsLocked(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "delmet-locked-key"
	testutil.SeedAPIKey(t, db, apiKey)

	var id int
	require.NoError(t, db.QueryRow(`SELECT id FROM metric WHERE name = 'Height'`).Scan(&id),
		"Height metric must be present in default seed")

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodDelete, c.BaseURL+"/metrics/"+strconv.Itoa(id), apiKey, nil, ""))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode,
		"locked metric must be 400, not deleted")

	// And the row is still there.
	var n int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM metric WHERE id = $1`, id).Scan(&n))
	assert.Equal(t, 1, n)
}

func TestSettingsHTTP_DeleteMetric_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "delmet-key"
	testutil.SeedAPIKey(t, db, apiKey)

	// Insert a non-locked metric.
	res, err := db.Exec(`INSERT INTO metric (name, unit, lock) VALUES ('Width', 'cm', 0)`)
	require.NoError(t, err)
	id, _ := res.LastInsertId()

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodDelete, c.BaseURL+"/metrics/"+strconv.FormatInt(id, 10), apiKey, nil, ""))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var n int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM metric WHERE id = $1`, id).Scan(&n))
	assert.Zero(t, n)
}

// ---------------------------------------------------------------------------
// AddActivityHandler / UpdateActivityHandler / DeleteActivityHandler
// ---------------------------------------------------------------------------

func TestSettingsHTTP_AddActivity_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addact-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	body := testutil.JSONBody(t, map[string]string{"activity_name": "Prune"})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/activities", apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
}

// TestSettingsHTTP_AddActivity_RejectsReservedName verifies the handler
// blocks the three reserved built-in names ("Water", "Feed", "Note").
func TestSettingsHTTP_AddActivity_RejectsReservedName(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addact-reserved-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	for _, name := range []string{"Water", "Feed", "Note"} {
		t.Run(name, func(t *testing.T) {
			body := testutil.JSONBody(t, map[string]string{"activity_name": name})
			resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/activities", apiKey, body, "application/json"))
			require.NoError(t, err)
			defer testutil.DrainAndClose(resp)
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode,
				"reserved activity name %q must be rejected", name)
		})
	}
}

func TestSettingsHTTP_UpdateActivity_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "updact-key"
	testutil.SeedAPIKey(t, db, apiKey)

	res, err := db.Exec(`INSERT INTO activity (name, lock) VALUES ('Old', 0)`)
	require.NoError(t, err)
	id, _ := res.LastInsertId()

	c := server.NewClient(t)
	body := testutil.JSONBody(t, map[string]string{"activity_name": "New"})
	resp, err := c.Do(testutil.APIReq(t, http.MethodPut, c.BaseURL+"/activities/"+strconv.FormatInt(id, 10), apiKey, body, "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var name string
	require.NoError(t, db.QueryRow(`SELECT name FROM activity WHERE id = $1`, id).Scan(&name))
	assert.Equal(t, "New", name)
}

func TestSettingsHTTP_DeleteActivity_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "delact-key"
	testutil.SeedAPIKey(t, db, apiKey)

	res, err := db.Exec(`INSERT INTO activity (name, lock) VALUES ('Doomed', 0)`)
	require.NoError(t, err)
	id, _ := res.LastInsertId()

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodDelete, c.BaseURL+"/activities/"+strconv.FormatInt(id, 10), apiKey, nil, ""))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var n int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM activity WHERE id = $1`, id).Scan(&n))
	assert.Zero(t, n)
}

// ---------------------------------------------------------------------------
// GetLogs (GET /settings/logs) and DownloadLogs (GET /settings/logs/download)
//
// Both read from <LogsDir>/app.log or <LogsDir>/access.log. Tests pass
// WithLogsDir(t.TempDir()) and write the fixture into that root so
// each test owns its own log tree and can run in parallel.
// ---------------------------------------------------------------------------

func TestSettingsHTTP_GetLogs_HappyPath(t *testing.T) {
	t.Parallel()

	logsDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(logsDir, "app.log"), []byte("first\nsecond\nthird\n"), 0o644))

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db, testutil.WithLogsDir(logsDir))

	const apiKey = "logs-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodGet, c.BaseURL+"/settings/logs?lines=10", apiKey, nil, ""))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var got struct {
		Lines string `json:"lines"`
		Total int    `json:"total"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Contains(t, got.Lines, "first")
	assert.Contains(t, got.Lines, "third")
}

func TestSettingsHTTP_GetLogs_FileMissingReturnsError(t *testing.T) {
	t.Parallel()
	// LogsDir points at an empty tempdir — no app.log inside.

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db, testutil.WithLogsDir(t.TempDir()))

	const apiKey = "logs-missing-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodGet, c.BaseURL+"/settings/logs", apiKey, nil, ""))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode,
		"missing log file currently surfaces as 500 (apiInternalError)")
}

func TestSettingsHTTP_DownloadLogs_HappyPath(t *testing.T) {
	t.Parallel()

	logsDir := t.TempDir()
	const payload = "log-line-one\nlog-line-two\n"
	require.NoError(t, os.WriteFile(filepath.Join(logsDir, "app.log"), []byte(payload), 0o644))

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db, testutil.WithLogsDir(logsDir))

	const apiKey = "logdl-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodGet, c.BaseURL+"/settings/logs/download", apiKey, nil, ""))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Disposition"), "app.log")
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, payload, string(body))
}

func TestSettingsHTTP_DownloadLogs_FileMissingReturns404(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db, testutil.WithLogsDir(t.TempDir()))

	const apiKey = "logdl-missing-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodGet, c.BaseURL+"/settings/logs/download?file=access", apiKey, nil, ""))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

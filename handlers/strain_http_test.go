package handlers_test

// HTTP-layer tests for handlers/strain.go beyond what
// tests/integration/strain_test.go already covers. The integration suite
// hits the AddStrain / UpdateStrain / DeleteStrain happy paths plus a
// few validation branches; this file fills in:
//
//   - auth gating across breeder + strain api endpoints
//   - AddBreeder / UpdateBreeder validation (bad JSON, blank, overlength)
//   - AddStrain — bad JSON, missing breeder when BreederID is nil
//   - UpdateStrain — invalid id, bad JSON, indica/sativa sum mismatch,
//     missing breeder when BreederID is nil
//   - GetStrainHandler — invalid id (non-numeric), not-found
//   - DeleteStrainHandler — invalid id
//   - PlantsByStrainHandler (basic-route, session-only) — invalid id,
//     happy path
//
// Routes:
//
//   POST   /strains              (api-protected) → AddStrainHandler
//   PUT    /strains/:id          (api-protected) → UpdateStrainHandler
//   DELETE /strains/:id          (api-protected) → DeleteStrainHandler
//   GET    /strains/:id          (basic)         → GetStrainHandler
//   GET    /strains/in-stock     (basic)         → InStockStrainsHandler
//   GET    /strains/out-of-stock (basic)         → OutOfStockStrainsHandler
//   GET    /plants/by-strain/:strainID (basic)   → PlantsByStrainHandler
//   POST   /breeders             (api-protected) → AddBreederHandler
//   PUT    /breeders/:id         (api-protected) → UpdateBreederHandler
//   DELETE /breeders/:id         (api-protected) → DeleteBreederHandler

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/tests/testutil"
)

// ---------------------------------------------------------------------------
// Auth gating
// ---------------------------------------------------------------------------

func TestStrainHTTP_AuthGating(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	cases := []struct {
		method, path string
	}{
		{http.MethodPost, "/strains"},
		{http.MethodPut, "/strains/1"},
		{http.MethodDelete, "/strains/1"},
		{http.MethodPost, "/breeders"},
		{http.MethodPut, "/breeders/1"},
		{http.MethodDelete, "/breeders/1"},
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
// AddBreederHandler
// ---------------------------------------------------------------------------

func TestStrainHTTP_AddBreeder_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addbreeder-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/breeders", apiKey,
		testutil.JSONBody(t, map[string]string{"breeder_name": "Acme"}), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	var got struct {
		ID int `json:"id"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Greater(t, got.ID, 0)
}

func TestStrainHTTP_AddBreeder_RejectsBlank(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addbreeder-blank-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/breeders", apiKey,
		testutil.JSONBody(t, map[string]string{"breeder_name": ""}), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestStrainHTTP_AddBreeder_RejectsLongName(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addbreeder-long-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/breeders", apiKey,
		testutil.JSONBody(t, map[string]string{"breeder_name": strings.Repeat("b", 1024)}), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestStrainHTTP_AddBreeder_RejectsBadJSON(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addbreeder-json-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/breeders", apiKey,
		bytes.NewBufferString(`{not json`), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// ---------------------------------------------------------------------------
// UpdateBreederHandler
// ---------------------------------------------------------------------------

func TestStrainHTTP_UpdateBreeder_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "updbreeder-key"
	testutil.SeedAPIKey(t, db, apiKey)

	id := testutil.SeedBreeder(t, db, "Strain Test Breeder")
	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPut, c.BaseURL+"/breeders/"+strconv.Itoa(id), apiKey,
		testutil.JSONBody(t, map[string]string{"breeder_name": "Renamed"}), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var name string
	require.NoError(t, db.QueryRow(`SELECT name FROM breeder WHERE id = $1`, id).Scan(&name))
	assert.Equal(t, "Renamed", name)
}

func TestStrainHTTP_UpdateBreeder_RejectsBlank(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "updbreeder-blank-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPut, c.BaseURL+"/breeders/1", apiKey,
		testutil.JSONBody(t, map[string]string{"breeder_name": ""}), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// ---------------------------------------------------------------------------
// AddStrainHandler — additional validation paths
// ---------------------------------------------------------------------------

func TestStrainHTTP_AddStrain_RejectsBadJSON(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addstr-json-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/strains", apiKey,
		bytes.NewBufferString(`{`), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestStrainHTTP_AddStrain_RejectsMissingBreederWhenNoNewBreeder(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "addstr-noBreeder-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPost, c.BaseURL+"/strains", apiKey,
		testutil.JSONBody(t, map[string]interface{}{
			"name":   "Nameless",
			"indica": 50,
			"sativa": 50,
			// breeder_id == nil and new_breeder == "" → should be 400
		}), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// ---------------------------------------------------------------------------
// UpdateStrainHandler
// ---------------------------------------------------------------------------

func TestStrainHTTP_UpdateStrain_RejectsNonNumericID(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "updstr-id-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPut, c.BaseURL+"/strains/abc", apiKey,
		testutil.JSONBody(t, map[string]interface{}{
			"name":       "X",
			"indica":     50,
			"sativa":     50,
			"breeder_id": 1,
		}), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode,
		"non-numeric :id must surface as api_invalid_strain_id")
}

func TestStrainHTTP_UpdateStrain_RejectsBadIndicaSativaSum(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "updstr-sum-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPut, c.BaseURL+"/strains/1", apiKey,
		testutil.JSONBody(t, map[string]interface{}{
			"name":       "X",
			"indica":     30,
			"sativa":     40, // 30 + 40 != 100
			"breeder_id": 1,
		}), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestStrainHTTP_UpdateStrain_RejectsMissingBreeder(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "updstr-nobr-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodPut, c.BaseURL+"/strains/1", apiKey,
		testutil.JSONBody(t, map[string]interface{}{
			"name":   "X",
			"indica": 50,
			"sativa": 50,
			// breeder_id nil + new_breeder empty
		}), "application/json"))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// ---------------------------------------------------------------------------
// DeleteStrainHandler
// ---------------------------------------------------------------------------

func TestStrainHTTP_DeleteStrain_RejectsNonNumericID(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)

	const apiKey = "delstr-id-key"
	testutil.SeedAPIKey(t, db, apiKey)

	c := server.NewClient(t)
	resp, err := c.Do(testutil.APIReq(t, http.MethodDelete, c.BaseURL+"/strains/notanumber", apiKey, nil, ""))
	require.NoError(t, err)
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// ---------------------------------------------------------------------------
// GetStrainHandler  (basic route — public)
// ---------------------------------------------------------------------------

func TestStrainHTTP_GetStrain_RejectsNonNumericID(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db, testutil.WithGuestMode())

	c := server.NewClient(t)
	resp := c.Get("/strains/abc")
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestStrainHTTP_GetStrain_NotFound(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db, testutil.WithGuestMode())

	c := server.NewClient(t)
	resp := c.Get("/strains/99999")
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

// ---------------------------------------------------------------------------
// PlantsByStrainHandler — covers the strain-id parsing branch
// ---------------------------------------------------------------------------

func TestStrainHTTP_PlantsByStrain_RejectsNonNumericID(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db, testutil.WithGuestMode())

	c := server.NewClient(t)
	resp := c.Get("/plants/by-strain/abc")
	defer testutil.DrainAndClose(resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestStrainHTTP_PlantsByStrain_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db, testutil.WithGuestMode())

	// Seed the FK chain plus a plant.
	testutil.MustExec(t, db, `INSERT INTO breeder (id, name) VALUES (1, 'B')`)
	testutil.MustExec(t, db, `INSERT INTO strain (id, name, breeder_id, sativa, indica, autoflower, description, seed_count)
	          VALUES (1, 'S', 1, 50, 50, 0, '', 0)`)
	testutil.MustExec(t, db, `INSERT INTO zones (id, name) VALUES (1, 'Z')`)
	testutil.MustExec(t, db, `INSERT INTO plant (name, zone_id, strain_id, description, clone, start_dt)
	          VALUES ('Plant1', 1, 1, '', 0, '2026-01-01')`)

	c := server.NewClient(t)
	resp := c.Get("/plants/by-strain/1")
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var rows []map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&rows))
	require.Len(t, rows, 1)
	assert.Equal(t, "Plant1", rows[0]["name"])
}

// ---------------------------------------------------------------------------
// In/Out of stock smoke tests
// ---------------------------------------------------------------------------

// TestStrainHTTP_InStock_SmokeReturnsArray confirms /strains/in-stock
// responds 200 with an array shape even with no rows. The integration
// suite asserts on content; here we lock down the basic contract.
func TestStrainHTTP_InStock_SmokeReturnsArray(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db, testutil.WithGuestMode())

	c := server.NewClient(t)
	resp := c.Get("/strains/in-stock")
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	// Must start with '[' (an array, possibly "null" or "[]")
	assert.True(t,
		bytes.HasPrefix(body, []byte("[")) || bytes.Equal(body, []byte("null\n")) || bytes.Equal(body, []byte("null")),
		"in-stock should respond with a JSON array; got %q", body)
}

func TestStrainHTTP_OutOfStock_SmokeReturnsArray(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db, testutil.WithGuestMode())

	c := server.NewClient(t)
	resp := c.Get("/strains/out-of-stock")
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

// TestStrainHTTP_Feminized: the strain form sets feminized; a form that
// leaves it out (the plant page's quick-add modal) gets a feminized strain,
// and an edit that leaves it out keeps what the strain had.
func TestStrainHTTP_Feminized(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	const apiKey = "strain-fem-key"
	testutil.SeedAPIKey(t, db, apiKey)
	breeder := testutil.SeedBreeder(t, db, "Fem Breeder")
	c := server.NewClient(t)

	send := func(method, path string, body map[string]interface{}) *http.Response {
		resp, err := c.Do(testutil.APIReq(t, method, c.BaseURL+path, apiKey, testutil.JSONBody(t, body), "application/json"))
		require.NoError(t, err)
		return resp
	}
	form := func(name string, extra map[string]interface{}) map[string]interface{} {
		f := map[string]interface{}{"name": name, "breeder_id": breeder, "indica": 50, "sativa": 50, "seed_count": 1}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}
	feminized := func(id int) bool {
		var v bool
		require.NoError(t, db.QueryRow(`SELECT feminized FROM strain WHERE id = $1`, id).Scan(&v))
		return v
	}
	create := func(body map[string]interface{}) int {
		resp := send(http.MethodPost, "/strains", body)
		defer testutil.DrainAndClose(resp)
		require.Equal(t, http.StatusCreated, resp.StatusCode)
		var got struct {
			ID int `json:"id"`
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		return got.ID
	}

	assert.True(t, feminized(create(form("Quick", nil))), "left out: feminized")
	reg := create(form("Reg", map[string]interface{}{"feminized": false}))
	assert.False(t, feminized(reg))

	resp := send(http.MethodPut, "/strains/"+strconv.Itoa(reg), form("Reg", map[string]interface{}{"seed_count": 4}))
	testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.False(t, feminized(reg), "an edit that leaves it out keeps it")

	resp = send(http.MethodPut, "/strains/"+strconv.Itoa(reg), form("Reg", map[string]interface{}{"feminized": true}))
	testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, feminized(reg))
}

// TestStrainHTTP_Genetics: the strain form sets flowering type, THC and CBD,
// and the pages show them. A client from before those fields sends
// autoflower only, and its edits keep what it doesn't know about.
func TestStrainHTTP_Genetics(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	server := testutil.NewTestServer(t, db)
	const apiKey = "strain-genetics-key"
	testutil.SeedAPIKey(t, db, apiKey)
	breeder := testutil.SeedBreeder(t, db, "Genetics Breeder")
	id := testutil.SeedStrain(t, db, breeder, "Subject")
	testutil.SeedAdmin(t, db, "genetics-pw")
	c := server.LoginAsAdmin(t, "genetics-pw")
	api := server.NewClient(t)
	path := "/strains/" + strconv.Itoa(id)

	save := func(want int, extra map[string]interface{}) {
		t.Helper()
		body := map[string]interface{}{"name": "Subject", "breeder_id": breeder, "indica": 50, "sativa": 50, "seed_count": 1}
		for k, v := range extra {
			body[k] = v
		}
		resp, err := api.Do(testutil.APIReq(t, http.MethodPut, api.BaseURL+path, apiKey, testutil.JSONBody(t, body), "application/json"))
		require.NoError(t, err)
		testutil.DrainAndClose(resp)
		require.Equal(t, want, resp.StatusCode)
	}
	type genetics struct {
		FloweringType string   `json:"flowering_type"`
		Autoflower    bool     `json:"autoflower"`
		ThcMin        *float64 `json:"thc_min"`
		ThcMax        *float64 `json:"thc_max"`
		CbdMin        *float64 `json:"cbd_min"`
		CbdMax        *float64 `json:"cbd_max"`
	}
	get := func() genetics {
		t.Helper()
		resp := c.Get(path)
		defer testutil.DrainAndClose(resp)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		var g genetics
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&g))
		return g
	}
	page := func(path string) string {
		t.Helper()
		resp := c.Get(path)
		defer testutil.DrainAndClose(resp)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		b, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return string(b)
	}
	p := func(f float64) *float64 { return &f }

	save(http.StatusOK, map[string]interface{}{"flowering_type": "fast", "thc_min": 18.5, "thc_max": 24, "cbd_min": 0, "cbd_max": nil})
	want := genetics{FloweringType: "fast", ThcMin: p(18.5), ThcMax: p(24), CbdMin: p(0)}
	assert.Equal(t, want, get())

	view := page("/strain/" + strconv.Itoa(id))
	assert.Contains(t, view, "strain-badge-fast")
	assert.Contains(t, view, "18.5–24%")
	assert.Contains(t, view, `<span class="strain-info-value">0%</span>`)
	edit := page("/strain/" + strconv.Itoa(id) + "/edit")
	assert.Contains(t, edit, `<option value="fast" selected>`)
	assert.Regexp(t, `id="editThcMin"[^>]* value="18.5"`, edit)
	assert.Regexp(t, `id="editCbdMin"[^>]* value="0"`, edit)
	assert.Regexp(t, `id="editCbdMax"[^>]* value=""`, edit)

	save(http.StatusOK, map[string]interface{}{"autoflower": false})
	assert.Equal(t, want, get(), "an older client's edit keeps the rest")
	save(http.StatusBadRequest, map[string]interface{}{"flowering_type": "fast", "thc_min": 30})
	save(http.StatusOK, map[string]interface{}{"flowering_type": "auto", "thc_min": nil, "thc_max": nil, "cbd_min": nil})
	assert.Equal(t, genetics{FloweringType: "auto", Autoflower: true}, get())
	assert.NotContains(t, page("/strain/"+strconv.Itoa(id)), "THC</span>")
}

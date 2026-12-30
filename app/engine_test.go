package app_test

import (
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/app"
	"isley/tests/testutil"
)

// TestNewEngine_HappyPath constructs an engine via the same path the
// integration tests use. The point of this test is per-package
// coverage reporting (Phase 8 of TEST_PLAN_2.md): every integration
// test already exercises NewEngine indirectly, but go test reports
// app/ at 0% because no _test.go file lives in the package. This file
// fixes the cosmetic.
func TestNewEngine_HappyPath(t *testing.T) {
	t.Parallel()

	db := testutil.NewTestDB(t)
	engine, err := app.NewEngine(app.Config{
		DB:            db,
		Assets:        testutil.RepoFS(t),
		Version:       "test",
		SessionSecret: []byte("isley-test-session-secret-32-by!"),
	})
	require.NoError(t, err)
	require.NotNil(t, engine)
}

// TestNewEngine_RejectsMissingDB verifies the constructor fails fast
// when the required DB handle is nil. Catches regressions where a
// new caller forgets to set Config.DB.
func TestNewEngine_RejectsMissingDB(t *testing.T) {
	t.Parallel()
	_, err := app.NewEngine(app.Config{})
	require.Error(t, err)
}

// Pages link static files by content hash, and a hashed URL may be cached
// for good.
func TestStaticAssets_Versioned(t *testing.T) {
	t.Parallel()
	server := testutil.NewTestServer(t, testutil.NewTestDB(t))
	c := server.NewClient(t)

	resp := c.Get("/login")
	body, err := io.ReadAll(resp.Body)
	testutil.DrainAndClose(resp)
	require.NoError(t, err)
	m := regexp.MustCompile(`src="(/static/js/theme\.js\?v=[0-9a-f]{8})"`).FindSubmatch(body)
	require.NotNil(t, m, "the login page links theme.js by hash")

	resp = c.Get(string(m[1]))
	testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "public, max-age=31536000, immutable", resp.Header.Get("Cache-Control"))

	resp = c.Get("/static/js/theme.js")
	testutil.DrainAndClose(resp)
	assert.Equal(t, "public, max-age=3600", resp.Header.Get("Cache-Control"), "unversioned links still revalidate")
}

// An installed Isley takes its icon from the manifest. It is public, since a
// browser reads it on the login page, and every icon it names must exist at
// the size it claims, or the browser falls back to scaling up the favicon.
func TestWebManifest_Icons(t *testing.T) {
	t.Parallel()
	server := testutil.NewTestServer(t, testutil.NewTestDB(t))
	c := server.NewClient(t)

	resp := c.Get("/login")
	page, err := io.ReadAll(resp.Body)
	testutil.DrainAndClose(resp)
	require.NoError(t, err)
	assert.Contains(t, string(page), `<link rel="manifest" href="/manifest.webmanifest"`)
	touch := regexp.MustCompile(`rel="apple-touch-icon" href="([^"]+)"`).FindSubmatch(page)
	require.NotNil(t, touch, "the page links the iOS icon")

	resp = c.Get("/manifest.webmanifest")
	defer testutil.DrainAndClose(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/manifest+json", resp.Header.Get("Content-Type"))
	var manifest struct {
		StartURL string `json:"start_url"`
		Display  string `json:"display"`
		Icons    []struct{ Src, Sizes, Purpose string }
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&manifest))
	assert.Equal(t, "/", manifest.StartURL)
	assert.Equal(t, "standalone", manifest.Display)

	sizes := map[string]string{string(touch[1]): "180x180"}
	purposes := map[string]bool{}
	for _, icon := range manifest.Icons {
		sizes[icon.Src] = icon.Sizes
		purposes[icon.Purpose] = true
	}
	assert.Len(t, sizes, 4)
	assert.True(t, purposes["any"] && purposes["maskable"], "a plain and a maskable icon")
	for src, want := range sizes {
		assert.Regexp(t, `\?v=[0-9a-f]{8}$`, src)
		img := c.Get(src)
		assert.Equal(t, http.StatusOK, img.StatusCode, src)
		conf, err := png.DecodeConfig(img.Body)
		testutil.DrainAndClose(img)
		require.NoError(t, err, src)
		assert.Equal(t, want, fmt.Sprintf("%dx%d", conf.Width, conf.Height), src)
	}
}

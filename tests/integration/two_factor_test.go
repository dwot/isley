package integration

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/chrono"
	"isley/handlers"
	"isley/ratelimit"
	"isley/tests/testutil"
	"isley/twofactor"
)

const twoFactorPassword = "two-factor-pw"

var (
	totpSecretRE    = regexp.MustCompile(`id="totpSecret">([A-Z2-7]+)<`)
	recoveryCodesRE = regexp.MustCompile(`[a-z2-7]{4}-[a-z2-7]{4}-[a-z2-7]{4}-[a-z2-7]{4}`)
)

// twoFactorRig is a server whose clock the test moves, so every code belongs
// to a known time step.
type twoFactorRig struct {
	t      *testing.T
	db     *sql.DB
	server *testutil.TestServer
	clock  *chrono.FixedClock
	secret string
}

func newTwoFactorRig(t *testing.T, opts ...testutil.ServerOption) *twoFactorRig {
	t.Helper()
	r := &twoFactorRig{t: t, db: testutil.NewTestDB(t), clock: chrono.Fixed(time.Now())}
	// Room for many attempts; the limits have their own test.
	opts = append([]testutil.ServerOption{
		testutil.WithClock(r.clock),
		testutil.WithRateLimiterService(ratelimit.NewService(nil, ratelimit.NewLogin(1000, time.Minute))),
	}, opts...)
	r.server = testutil.NewTestServer(t, r.db, opts...)
	testutil.SeedAdmin(t, r.db, twoFactorPassword)
	return r
}

// nextCode moves the clock to an unused time step and returns its code.
func (r *twoFactorRig) nextCode() string {
	r.t.Helper()
	r.clock.Set(r.clock.Now().Add(time.Minute))
	return r.code()
}

func (r *twoFactorRig) code() string {
	r.t.Helper()
	code, err := totp.GenerateCode(r.secret, r.clock.Now())
	require.NoError(r.t, err)
	return code
}

// post submits a form of the page at from and returns the status, the
// redirect and the body.
func (r *twoFactorRig) post(c *testutil.Client, from, path string, fields map[string]string) (int, string, string) {
	r.t.Helper()
	form := url.Values{"csrf_token": {c.FetchCSRFToken(from)}}
	for k, v := range fields {
		form.Set(k, v)
	}
	resp := c.PostForm(path, form)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(r.t, err)
	return resp.StatusCode, resp.Header.Get("Location"), html.UnescapeString(string(body))
}

// enable turns two-factor on through the pages and returns the recovery codes.
func (r *twoFactorRig) enable(c *testutil.Client) []string {
	r.t.Helper()
	status, _, body := r.post(c, "/two-factor", "/two-factor/setup", map[string]string{"password": twoFactorPassword})
	require.Equal(r.t, http.StatusOK, status)
	m := totpSecretRE.FindStringSubmatch(body)
	require.Len(r.t, m, 2, "the setup page shows the secret")
	require.Contains(r.t, body, `src="data:image/png;base64,`, "and the QR code")
	r.secret = m[1]

	status, _, body = r.post(c, "/two-factor", "/two-factor/enable", map[string]string{"secret": r.secret, "code": r.nextCode()})
	require.Equal(r.t, http.StatusOK, status)
	codes := recoveryCodesRE.FindAllString(body, -1)
	require.Len(r.t, codes, twofactor.RecoveryCodes)
	return codes
}

// password submits the login form and expects to be asked for a code.
func (r *twoFactorRig) password() *testutil.Client {
	r.t.Helper()
	c := r.server.NewClient(r.t)
	status, loc, _ := r.post(c, "/login", "/login", map[string]string{"username": "admin", "password": twoFactorPassword})
	require.Equal(r.t, http.StatusFound, status)
	require.Equal(r.t, "/login/2fa", loc)
	return c
}

func (r *twoFactorRig) requireLoggedIn(c *testutil.Client, want bool) {
	r.t.Helper()
	page, api := c.Get("/settings"), c.Get("/settings/logs")
	page.Body.Close()
	api.Body.Close()
	if want {
		require.Equal(r.t, http.StatusOK, page.StatusCode)
		require.NotEqual(r.t, http.StatusUnauthorized, api.StatusCode)
		return
	}
	require.Equal(r.t, http.StatusFound, page.StatusCode)
	require.Equal(r.t, http.StatusUnauthorized, api.StatusCode)
}

func TestTwoFactor_LoginNeedsCode(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t)
	owner := r.server.LoginAsAdmin(t, twoFactorPassword)
	r.enable(owner)
	r.requireLoggedIn(owner, true)

	c := r.password()
	r.requireLoggedIn(c, false)

	status, _, _ := r.post(c, "/login/2fa", "/login/2fa", map[string]string{"code": "not-a-code"})
	require.Equal(t, http.StatusUnauthorized, status)
	r.requireLoggedIn(c, false)

	code := r.nextCode()
	status, loc, _ := r.post(c, "/login/2fa", "/login/2fa", map[string]string{"code": code[:3] + " " + code[3:]})
	require.Equal(t, http.StatusFound, status)
	require.Equal(t, "/", loc)
	r.requireLoggedIn(c, true)

	// The same code again, still inside its time step.
	again := r.password()
	status, _, _ = r.post(again, "/login/2fa", "/login/2fa", map[string]string{"code": code})
	require.Equal(t, http.StatusUnauthorized, status, "a code works once")

	// A code from an earlier step than the last one used.
	old, err := totp.GenerateCode(r.secret, r.clock.Now().Add(-30*time.Second))
	require.NoError(t, err)
	status, _, _ = r.post(again, "/login/2fa", "/login/2fa", map[string]string{"code": old})
	require.Equal(t, http.StatusUnauthorized, status)
}

func TestTwoFactor_CodePageNeedsPassword(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t)
	r.enable(r.server.LoginAsAdmin(t, twoFactorPassword))

	c := r.server.NewClient(t)
	resp := c.Get("/login/2fa")
	resp.Body.Close()
	require.Equal(t, "/login", resp.Header.Get("Location"))
	status, loc, _ := r.post(c, "/login", "/login/2fa", map[string]string{"code": r.nextCode()})
	require.Equal(t, http.StatusFound, status)
	require.Equal(t, "/login", loc)
	r.requireLoggedIn(c, false)

	// The password step runs out.
	late := r.password()
	r.clock.Set(r.clock.Now().Add(6 * time.Minute))
	resp = late.Get("/login/2fa")
	resp.Body.Close()
	require.Equal(t, "/login", resp.Header.Get("Location"))

	// And it ends when the password changes.
	stale := r.password()
	testutil.UpsertSetting(t, r.db, "session_version", "changed")
	resp = stale.Get("/login/2fa")
	resp.Body.Close()
	require.Equal(t, "/login", resp.Header.Get("Location"))
}

func TestTwoFactor_ForcedPasswordChangeComesAfterCode(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t)
	r.enable(r.server.LoginAsAdmin(t, twoFactorPassword))
	testutil.UpsertSetting(t, r.db, "force_password_change", "true")

	_, loc, _ := r.post(r.password(), "/login/2fa", "/login/2fa", map[string]string{"code": r.nextCode()})
	require.Equal(t, "/change-password", loc)
}

func TestTwoFactor_RecoveryCodes(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t)
	owner := r.server.LoginAsAdmin(t, twoFactorPassword)
	codes := r.enable(owner)

	c := r.password()
	typed := strings.ToUpper(strings.ReplaceAll(codes[0], "-", " "))
	status, loc, _ := r.post(c, "/login/2fa", "/login/2fa", map[string]string{"code": typed})
	require.Equal(t, http.StatusFound, status)
	require.Equal(t, "/", loc)
	r.requireLoggedIn(c, true)

	status, _, _ = r.post(r.password(), "/login/2fa", "/login/2fa", map[string]string{"code": codes[0]})
	require.Equal(t, http.StatusUnauthorized, status, "a recovery code works once")

	// New ones replace the old ones, and need the password and a code.
	path := "/two-factor/recovery-codes"
	status, _, _ = r.post(owner, "/two-factor", path, map[string]string{"password": "wrong", "code": r.nextCode()})
	require.Equal(t, http.StatusUnauthorized, status)
	status, _, _ = r.post(owner, "/two-factor", path, map[string]string{"password": twoFactorPassword, "code": "000"})
	require.Equal(t, http.StatusUnauthorized, status)
	status, _, body := r.post(owner, "/two-factor", path, map[string]string{"password": twoFactorPassword, "code": r.nextCode()})
	require.Equal(t, http.StatusOK, status)
	fresh := recoveryCodesRE.FindAllString(body, -1)
	require.Len(t, fresh, twofactor.RecoveryCodes)

	status, _, _ = r.post(r.password(), "/login/2fa", "/login/2fa", map[string]string{"code": codes[1]})
	require.Equal(t, http.StatusUnauthorized, status, "old codes are gone")
	status, _, _ = r.post(r.password(), "/login/2fa", "/login/2fa", map[string]string{"code": fresh[0]})
	require.Equal(t, http.StatusFound, status)

	// Nothing readable is stored.
	var plain int
	require.NoError(t, r.db.QueryRow(`SELECT COUNT(*) FROM two_factor_recovery_code WHERE code_hash LIKE '%-%'`).Scan(&plain))
	assert.Zero(t, plain)
}

func TestTwoFactor_CodeUsedOnceUnderConcurrency(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t)
	codes := r.enable(r.server.LoginAsAdmin(t, twoFactorPassword))

	for name, code := range map[string]string{"app": r.nextCode(), "recovery": codes[0]} {
		var passed atomic.Int32
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				if twofactor.Verify(context.Background(), r.db, code, r.clock.Now()) == nil {
					passed.Add(1)
				}
			})
		}
		wg.Wait()
		assert.LessOrEqual(t, passed.Load(), int32(1), name)
	}
}

func TestTwoFactor_SetupNeedsPasswordAndCode(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t)
	c := r.server.LoginAsAdmin(t, twoFactorPassword)

	status, _, body := r.post(c, "/two-factor", "/two-factor/setup", map[string]string{"password": "wrong"})
	require.Equal(t, http.StatusUnauthorized, status)
	require.NotRegexp(t, totpSecretRE, body)

	_, _, body = r.post(c, "/two-factor", "/two-factor/setup", map[string]string{"password": twoFactorPassword})
	r.secret = totpSecretRE.FindStringSubmatch(body)[1]

	// A wrong code keeps the same setup on screen; logins don't change yet.
	status, _, body = r.post(c, "/two-factor", "/two-factor/enable", map[string]string{"secret": r.secret, "code": "nope"})
	require.Equal(t, http.StatusUnauthorized, status)
	require.Equal(t, r.secret, totpSecretRE.FindStringSubmatch(body)[1])
	r.server.LoginAsAdmin(t, twoFactorPassword)

	// Someone who doesn't know the secret can't read it back or replace it.
	other := "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"
	code, err := totp.GenerateCode(other, r.clock.Now())
	require.NoError(t, err)
	status, _, body = r.post(c, "/two-factor", "/two-factor/enable", map[string]string{"secret": other, "code": code})
	require.Equal(t, http.StatusConflict, status)
	require.NotContains(t, body, r.secret)

	r.enable(c)
	status, _, body = r.post(c, "/two-factor", "/two-factor/setup", map[string]string{"password": twoFactorPassword})
	require.Equal(t, http.StatusConflict, status, "can't be set up again while on")
	require.NotRegexp(t, totpSecretRE, body)
}

func TestTwoFactor_EnableSignsOutOthers(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t)
	owner := r.server.LoginAsAdmin(t, twoFactorPassword)
	other := r.server.LoginAsAdmin(t, twoFactorPassword)
	r.enable(owner)

	// The API routes first: they must notice by themselves.
	resp := other.Get("/settings/logs")
	resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	r.requireLoggedIn(other, false)
	r.requireLoggedIn(owner, true)
}

// With guest mode on, "/" is public, so a stale session must not bounce
// between it and the login page.
func TestTwoFactor_StaleSessionCanLogInAgainInGuestMode(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t, testutil.WithGuestMode())
	c := r.server.LoginAsAdmin(t, twoFactorPassword)
	testutil.UpsertSetting(t, r.db, "session_version", "changed")

	status, loc, _ := r.post(c, "/login", "/login", map[string]string{"username": "admin", "password": twoFactorPassword})
	require.Equal(t, http.StatusFound, status)
	require.Equal(t, "/", loc)
}

func TestTwoFactor_Disable(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t)
	owner := r.server.LoginAsAdmin(t, twoFactorPassword)
	r.enable(owner)

	status, _, _ := r.post(owner, "/two-factor", "/two-factor/disable", map[string]string{"password": twoFactorPassword, "code": "000"})
	require.Equal(t, http.StatusUnauthorized, status)
	status, _, _ = r.post(owner, "/two-factor", "/two-factor/disable", map[string]string{"password": "wrong", "code": r.nextCode()})
	require.Equal(t, http.StatusUnauthorized, status)
	r.password()

	status, _, _ = r.post(owner, "/two-factor", "/two-factor/disable", map[string]string{"password": twoFactorPassword, "code": r.nextCode()})
	require.Equal(t, http.StatusFound, status)
	r.server.LoginAsAdmin(t, twoFactorPassword)

	var rows int
	require.NoError(t, r.db.QueryRow(`SELECT (SELECT COUNT(*) FROM two_factor) + (SELECT COUNT(*) FROM two_factor_recovery_code)`).Scan(&rows))
	assert.Zero(t, rows)
}

func TestTwoFactor_APIKeys(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t)
	r.enable(r.server.LoginAsAdmin(t, twoFactorPassword))
	seedHashedAPIKey(t, r.db, handlers.HashAPIKey("two-factor-key"))

	c := r.server.NewClient(t)
	resp := c.APIGet(t, "/api/overlay", "two-factor-key")
	resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode, "keys work without a code")

	resp = c.APIGet(t, "/two-factor", "two-factor-key")
	resp.Body.Close()
	assert.Equal(t, http.StatusFound, resp.StatusCode, "but can't manage two-factor")
}

func TestTwoFactor_AttemptLimits(t *testing.T) {
	t.Parallel()

	t.Run("per address", func(t *testing.T) {
		t.Parallel()
		r := newTwoFactorRig(t, testutil.WithRateLimiterService(
			ratelimit.NewService(nil, ratelimit.NewLogin(ratelimit.MaxLoginAttempts, 10*time.Minute))))
		r.enable(r.server.LoginAsAdmin(t, twoFactorPassword))
		c := r.password()
		for range ratelimit.MaxLoginAttempts {
			status, _, _ := r.post(c, "/login/2fa", "/login/2fa", map[string]string{"code": "wrong"})
			require.Equal(t, http.StatusUnauthorized, status)
		}
		status, _, _ := r.post(c, "/login/2fa", "/login/2fa", map[string]string{"code": r.nextCode()})
		require.Equal(t, http.StatusTooManyRequests, status, "even the right code is not checked")
	})

	t.Run("app codes in total", func(t *testing.T) {
		t.Parallel()
		r := newTwoFactorRig(t)
		codes := r.enable(r.server.LoginAsAdmin(t, twoFactorPassword))
		c := r.password()
		// Codes from an hour ago: well-formed and never valid now.
		stale, err := totp.GenerateCode(r.secret, r.clock.Now().Add(-time.Hour))
		require.NoError(t, err)
		for range ratelimit.MaxAppCodesPerHour {
			status, _, _ := r.post(c, "/login/2fa", "/login/2fa", map[string]string{"code": stale})
			require.Equal(t, http.StatusUnauthorized, status)
		}
		status, _, _ := r.post(c, "/login/2fa", "/login/2fa", map[string]string{"code": r.code()})
		require.Equal(t, http.StatusTooManyRequests, status)
		status, _, _ = r.post(c, "/login/2fa", "/login/2fa", map[string]string{"code": codes[0]})
		require.Equal(t, http.StatusFound, status, "a recovery code still gets the owner in")
	})
}

// A backup archive has no two-factor secret, and restoring one leaves the
// instance's own two-factor login as it is.
func TestTwoFactor_BackupsLeaveItAlone(t *testing.T) {
	t.Parallel()
	r := newTwoFactorRig(t)
	archive, _, err := handlers.BuildBackupArchive(r.db, handlers.BuildArchiveOptions{SensorDays: -1})
	require.NoError(t, err)
	before, err := handlers.ParseBackupArchive(archive)
	require.NoError(t, err)

	r.enable(r.server.LoginAsAdmin(t, twoFactorPassword))
	archive, _, err = handlers.BuildBackupArchive(r.db, handlers.BuildArchiveOptions{SensorDays: -1})
	require.NoError(t, err)
	assert.NotContains(t, unzipText(t, archive), r.secret)

	require.NoError(t, handlers.ApplyBackupToDB(context.Background(), r.db, before))
	c := r.password()
	status, _, _ := r.post(c, "/login/2fa", "/login/2fa", map[string]string{"code": r.nextCode()})
	require.Equal(t, http.StatusFound, status)
}

func unzipText(t *testing.T, archive []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	require.NoError(t, err)
	var all strings.Builder
	for _, f := range zr.File {
		rc, err := f.Open()
		require.NoError(t, err)
		_, err = io.Copy(&all, rc)
		require.NoError(t, err)
		rc.Close()
	}
	return all.String()
}

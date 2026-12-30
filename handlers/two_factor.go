package handlers

import (
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"

	"isley/logger"
	"isley/twofactor"
	"isley/utils"
)

// pendingLoginTTL is how long a login waits for its code after the password.
const pendingLoginTTL = 5 * time.Minute

// Session values of a login that has passed the password and not the code.
// logged_in is only set once both are done.
const (
	sessPendingSince    = "2fa_pending_since"
	sessPendingRemember = "2fa_pending_remember"
)

// errTooManyCodes means a code wasn't checked because of too many attempts.
var errTooManyCodes = errors.New("too many two-factor attempts")

// checkCode verifies and uses up a code, within the attempt limits: per
// client address, and for app codes also in total, since six digits could
// otherwise be guessed from many addresses. Recovery codes are outside that
// total, so using it up can't lock the owner out.
func checkCode(c *gin.Context, code string) error {
	limits := RateLimiterServiceFromContext(c)
	if !limits.Login().Allow("2fa:" + c.ClientIP()) {
		return errTooManyCodes
	}
	if twofactor.IsAppCode(code) && !limits.AppCodes().Allow("2fa") {
		return errTooManyCodes
	}
	return twofactor.Verify(c.Request.Context(), DBFromContext(c), code, ServicesFromContext(c).Clock().Now())
}

// twoFactorError turns an error into a status and a translation key,
// logging the ones that aren't the user's doing.
func twoFactorError(c *gin.Context, err error) (int, string) {
	switch {
	case errors.Is(err, twofactor.ErrBadCode):
		logger.Log.WithField("ip", c.ClientIP()).Warn("Two-factor code rejected")
		return http.StatusUnauthorized, "two_factor_err_code"
	case errors.Is(err, errTooManyCodes):
		logger.Log.WithField("ip", c.ClientIP()).Warn("Too many two-factor attempts")
		return http.StatusTooManyRequests, "two_factor_err_limit"
	case errors.Is(err, twofactor.ErrNoSetup), errors.Is(err, twofactor.ErrOn), errors.Is(err, twofactor.ErrOff):
		return http.StatusConflict, "two_factor_err_state"
	}
	logger.Log.WithError(err).Error("Two-factor authentication failed")
	return http.StatusInternalServerError, "api_database_error"
}

// ---------------------------------------------------------------------------
// Login, second step
// ---------------------------------------------------------------------------

// startPendingLogin remembers that the password was right and asks for the
// code. The session holds nothing secret: its cookie is signed, not hidden.
func startPendingLogin(c *gin.Context, remember bool) {
	session := sessions.Default(c)
	session.Clear()
	session.Options(sessionOptions(false))
	version, _ := GetSetting(DBFromContext(c), "session_version")
	session.Set("csrf_token", GenerateCSRFToken())
	session.Set("session_version", version)
	session.Set(sessPendingSince, ServicesFromContext(c).Clock().Now().Unix())
	session.Set(sessPendingRemember, remember)
	session.Save()
	c.Redirect(http.StatusFound, "/login/2fa")
}

// loginPending reports whether this session passed the password lately, and
// the password hasn't changed since.
func loginPending(c *gin.Context) bool {
	session := sessions.Default(c)
	since, ok := session.Get(sessPendingSince).(int64)
	if !ok {
		return false
	}
	version, err := GetSetting(DBFromContext(c), "session_version")
	if err != nil || session.Get("session_version") != version {
		return false
	}
	age := ServicesFromContext(c).Clock().Now().Sub(time.Unix(since, 0))
	return age < pendingLoginTTL
}

// ShowLoginCode renders GET /login/2fa.
func ShowLoginCode(c *gin.Context) {
	if !loginPending(c) {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	renderAuthPage(c, http.StatusOK, "views/login-2fa.html", nil)
}

// HandleLoginCode processes POST /login/2fa.
func HandleLoginCode(c *gin.Context) {
	if !loginPending(c) {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	err := checkCode(c, c.PostForm("code"))
	if errors.Is(err, twofactor.ErrOff) {
		// Turned off in the meantime: the password alone is enough again.
		c.Redirect(http.StatusFound, "/login")
		return
	}
	if err != nil {
		status, key := twoFactorError(c, err)
		renderAuthPage(c, status, "views/login-2fa.html", gin.H{"Error": T(c, key)})
		return
	}
	remember, _ := sessions.Default(c).Get(sessPendingRemember).(bool)
	completeLogin(c, remember)
}

// ---------------------------------------------------------------------------
// Turning it on and off
// ---------------------------------------------------------------------------

// These pages are for the browser session only: API keys can't use them.

// ShowTwoFactor renders GET /two-factor.
func ShowTwoFactor(c *gin.Context) {
	renderTwoFactor(c, http.StatusOK, nil)
}

// renderTwoFactor renders the page with the current status. The page can
// show a secret or recovery codes, so it is never cached.
func renderTwoFactor(c *gin.Context, status int, fields gin.H) {
	st, err := twofactor.GetStatus(c.Request.Context(), DBFromContext(c))
	if err != nil {
		logger.Log.WithError(err).Error("Failed to read two-factor status")
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Header("Cache-Control", "no-store")
	data := gin.H{"enabled": st.Enabled, "recoveryLeft": st.RecoveryCodes}
	for k, v := range fields {
		data[k] = v
	}
	renderAuthPage(c, status, "views/two-factor.html", data)
}

func renderTwoFactorError(c *gin.Context, err error, fields gin.H) {
	status, key := twoFactorError(c, err)
	data := gin.H{"Error": T(c, key)}
	for k, v := range fields {
		data[k] = v
	}
	renderTwoFactor(c, status, data)
}

func setupFields(s twofactor.Setup) gin.H {
	return gin.H{
		"secret": s.Secret,
		// Our own PNG, so it is safe to mark as a URL.
		"qr": template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(s.QR)),
	}
}

// confirmPassword checks the password field, so that a session left open or
// stolen isn't enough. It renders the error itself.
func confirmPassword(c *gin.Context) bool {
	if !RateLimiterServiceFromContext(c).Login().Allow(c.ClientIP()) {
		renderTwoFactorError(c, errTooManyCodes, nil)
		return false
	}
	hash, err := GetSetting(DBFromContext(c), "auth_password")
	if err != nil {
		renderTwoFactorError(c, err, nil)
		return false
	}
	if !utils.CheckPasswordHash(c.PostForm("password"), hash) {
		renderTwoFactor(c, http.StatusUnauthorized, gin.H{"Error": T(c, "two_factor_err_password")})
		return false
	}
	return true
}

func accountName(c *gin.Context) string {
	name, _ := GetSetting(DBFromContext(c), "auth_username")
	return name
}

// SetupTwoFactor processes POST /two-factor/setup: it makes a secret and
// shows it. Nothing changes for logins until EnableTwoFactor.
func SetupTwoFactor(c *gin.Context) {
	if !confirmPassword(c) {
		return
	}
	setup, err := twofactor.Begin(c.Request.Context(), DBFromContext(c), accountName(c))
	if err != nil {
		renderTwoFactorError(c, err, nil)
		return
	}
	renderTwoFactor(c, http.StatusOK, setupFields(setup))
}

// EnableTwoFactor processes POST /two-factor/enable: a code from the app
// confirms the setup. Every other session is signed out.
func EnableTwoFactor(c *gin.Context) {
	ctx, db := c.Request.Context(), DBFromContext(c)
	secret := c.PostForm("secret")
	codes, err := twofactor.Enable(ctx, db, secret, c.PostForm("code"), ServicesFromContext(c).Clock().Now())
	if errors.Is(err, twofactor.ErrBadCode) {
		setup, resumeErr := twofactor.Resume(ctx, db, secret, accountName(c))
		if resumeErr != nil {
			renderTwoFactorError(c, resumeErr, nil)
			return
		}
		renderTwoFactorError(c, err, setupFields(setup))
		return
	}
	if err != nil {
		renderTwoFactorError(c, err, nil)
		return
	}
	if err := signOutOthers(c); err != nil {
		// It is on, and the codes can't be shown again: show them anyway.
		logger.Log.WithError(err).Error("Two-factor is on, but other sessions could not be signed out")
	}
	logger.Log.Info("Two-factor authentication turned on")
	renderTwoFactor(c, http.StatusOK, gin.H{"codes": codes})
}

// DisableTwoFactor processes POST /two-factor/disable.
func DisableTwoFactor(c *gin.Context) {
	if !confirmPassword(c) {
		return
	}
	if err := checkCode(c, c.PostForm("code")); err != nil {
		renderTwoFactorError(c, err, nil)
		return
	}
	if _, err := twofactor.Disable(c.Request.Context(), DBFromContext(c)); err != nil {
		renderTwoFactorError(c, err, nil)
		return
	}
	logger.Log.Info("Two-factor authentication turned off")
	c.Redirect(http.StatusFound, "/two-factor")
}

// ReplaceRecoveryCodes processes POST /two-factor/recovery-codes.
func ReplaceRecoveryCodes(c *gin.Context) {
	if !confirmPassword(c) {
		return
	}
	if err := checkCode(c, c.PostForm("code")); err != nil {
		renderTwoFactorError(c, err, nil)
		return
	}
	codes, err := twofactor.NewRecoveryCodes(c.Request.Context(), DBFromContext(c))
	if err != nil {
		renderTwoFactorError(c, err, nil)
		return
	}
	renderTwoFactor(c, http.StatusOK, gin.H{"codes": codes})
}

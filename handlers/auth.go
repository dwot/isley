package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"isley/logger"
	"isley/scope"
	"isley/twofactor"
	"isley/utils"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// SecureCookies controls the Secure flag on session cookies.
// Set via the ISLEY_SECURE_COOKIES environment variable.
var SecureCookies = strings.EqualFold(os.Getenv("ISLEY_SECURE_COOKIES"), "true")

// ---------------------------------------------------------------------------
// CSRF token generation
// ---------------------------------------------------------------------------

// GenerateCSRFToken creates a cryptographically random hex token.
func GenerateCSRFToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		logger.Log.WithError(err).Error("Failed to generate CSRF token")
		return ""
	}
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------------------
// Password validation
// ---------------------------------------------------------------------------

// ValidatePasswordComplexity checks that a password meets minimum security
// requirements. Returns an empty string on success or an error message.
func ValidatePasswordComplexity(password string) string {
	if len(password) < MinPasswordLength {
		return "Password must be at least 8 characters long"
	}
	return ""
}

// ---------------------------------------------------------------------------
// Auth handlers
// ---------------------------------------------------------------------------

// renderAuthPage renders one of the pages around logging in, which have no
// navigation. fields adds the page's own data.
func renderAuthPage(c *gin.Context, status int, template string, fields gin.H) {
	lang := utils.GetLanguage(c)
	data := gin.H{
		"lcl":             utils.TranslationService.GetTranslations(lang),
		"languages":       utils.AvailableLanguages,
		"currentLanguage": lang,
		"csrfToken":       c.GetString("csrf_token"),
		"cspNonce":        c.GetString("cspNonce"),
	}
	for k, v := range fields {
		data[k] = v
	}
	c.HTML(status, template, data)
}

// sessionOptions are the session cookie's settings. remember keeps it for 14
// days; otherwise it ends with the browser session.
func sessionOptions(remember bool) sessions.Options {
	o := sessions.Options{
		Path:     "/",
		HttpOnly: true,
		Secure:   SecureCookies,
		SameSite: http.SameSiteLaxMode,
	}
	if remember {
		o.MaxAge = 14 * 24 * 60 * 60
	}
	return o
}

// HandleLogin processes the POST /login form submission. With two-factor
// authentication on, a right password leads to the code page.
func HandleLogin(c *gin.Context) {
	username := c.PostForm("username")
	password := c.PostForm("password")
	remember := c.PostForm("remember") == "on" || c.PostForm("remember") == "true"

	db := DBFromContext(c)

	storedUsername, _ := GetSetting(db, "auth_username")
	storedPasswordHash, _ := GetSetting(db, "auth_password")

	if username != storedUsername || !utils.CheckPasswordHash(password, storedPasswordHash) {
		renderAuthPage(c, http.StatusUnauthorized, "views/login.html", gin.H{"Error": "Invalid username or password"})
		return
	}

	// SECURITY: if this can't be read, nobody gets in on the password alone.
	twoFactor, err := twofactor.GetStatus(c.Request.Context(), db)
	if err != nil {
		logger.Log.WithError(err).Error("Failed to read two-factor status")
		renderAuthPage(c, http.StatusInternalServerError, "views/login.html", gin.H{"Error": T(c, "api_database_error")})
		return
	}
	if twoFactor.Enabled {
		startPendingLogin(c, remember)
		return
	}
	completeLogin(c, remember)
}

// completeLogin starts the logged-in session once every step has passed.
func completeLogin(c *gin.Context, remember bool) {
	db := DBFromContext(c)
	forcePasswordChange, _ := GetSetting(db, "force_password_change")
	session := sessions.Default(c)

	// SECURITY: Regenerate session to prevent session fixation attacks.
	// Clear the old session data and generate a new CSRF token.
	session.Clear()
	session.Options(sessionOptions(remember))

	// Generate a fresh CSRF token for the new session
	session.Set("csrf_token", GenerateCSRFToken())
	session.Set("logged_in", true)
	session.Set("force_password_change", forcePasswordChange == "true")

	// Store current session version so it can be validated later
	sessionVersion, _ := GetSetting(db, "session_version")
	session.Set("session_version", sessionVersion)
	session.Save()

	if forcePasswordChange == "true" {
		c.Redirect(http.StatusFound, "/change-password")
		return
	}

	c.Redirect(http.StatusFound, "/")
}

// NewSessionVersion returns a value for the session_version setting. Saving
// a new one signs out every session that carries the old one.
func NewSessionVersion() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

// signOutOthers ends every session but the current one.
func signOutOthers(c *gin.Context) error {
	version := NewSessionVersion()
	if err := UpdateSetting(DBFromContext(c), ConfigStoreFromContext(c), "session_version", version); err != nil {
		return err
	}
	session := sessions.Default(c)
	session.Set("session_version", version)
	return session.Save()
}

// SessionLoggedIn reports whether the request has a logged-in session that
// is still valid. A stale one (the password or two-factor authentication has
// changed since) is cleared, keeping the CSRF token the page may be using.
func SessionLoggedIn(c *gin.Context) bool {
	session := sessions.Default(c)
	if loggedIn, _ := session.Get("logged_in").(bool); !loggedIn {
		return false
	}
	dbVersion, _ := GetSetting(DBFromContext(c), "session_version")
	sessVersion, _ := session.Get("session_version").(string)
	if dbVersion != "" && sessVersion != dbVersion {
		session.Clear()
		session.Set("csrf_token", c.GetString("csrf_token"))
		session.Save()
		return false
	}
	return true
}

// HandleLogout clears the session and redirects to the login page.
func HandleLogout(c *gin.Context) {
	session := sessions.Default(c)
	session.Clear()
	session.Save()
	c.Redirect(http.StatusFound, "/login")
}

var (
	errWrongPassword = errors.New("wrong password")
	errTooManyLogins = errors.New("too many password attempts")
)

// checkPassword compares password with the login password. It shares the
// login form's attempt limit, so a session can't be used to guess it.
func checkPassword(c *gin.Context, password string) error {
	if !RateLimiterServiceFromContext(c).Login().Allow(c.ClientIP()) {
		return errTooManyLogins
	}
	hash, err := GetSetting(DBFromContext(c), "auth_password")
	if err != nil {
		return err
	}
	if !utils.CheckPasswordHash(password, hash) {
		return errWrongPassword
	}
	return nil
}

// passwordChangeForced reports whether this is the forced change after a
// login, where the current password was typed moments ago and isn't asked
// for again. The setting has to agree with the session, whose cookie could
// be an old one.
func passwordChangeForced(c *gin.Context) bool {
	if forced, _ := sessions.Default(c).Get("force_password_change").(bool); !forced {
		return false
	}
	setting, _ := GetSetting(DBFromContext(c), "force_password_change")
	return setting == "true"
}

// ShowChangePassword renders GET /change-password.
func ShowChangePassword(c *gin.Context) {
	renderChangePassword(c, http.StatusOK, "")
}

func renderChangePassword(c *gin.Context, status int, errMsg string) {
	renderAuthPage(c, status, "views/change-password.html", gin.H{
		"Error": errMsg, "askCurrent": !passwordChangeForced(c),
	})
}

// HandleChangePassword processes the POST /change-password form submission.
func HandleChangePassword(c *gin.Context) {
	newPassword := c.PostForm("new_password")
	confirmPassword := c.PostForm("confirm_password")

	if newPassword != confirmPassword {
		renderChangePassword(c, http.StatusBadRequest, "Passwords do not match")
		return
	}

	// SECURITY: Enforce password complexity requirements
	if errMsg := ValidatePasswordComplexity(newPassword); errMsg != "" {
		renderChangePassword(c, http.StatusBadRequest, errMsg)
		return
	}

	// SECURITY: an open or stolen session isn't enough to take over the login.
	if !passwordChangeForced(c) {
		switch err := checkPassword(c, c.PostForm("current_password")); {
		case errors.Is(err, errWrongPassword):
			renderChangePassword(c, http.StatusUnauthorized, T(c, "current_password_wrong"))
			return
		case errors.Is(err, errTooManyLogins):
			renderChangePassword(c, http.StatusTooManyRequests, T(c, "api_rate_limit_exceeded"))
			return
		case err != nil:
			logger.Log.WithError(err).Error("Failed to check the current password")
			renderChangePassword(c, http.StatusInternalServerError, T(c, "api_database_error"))
			return
		}
	}

	hashedPassword, _ := utils.HashPassword(newPassword)

	db := DBFromContext(c)
	store := ConfigStoreFromContext(c)

	UpdateSetting(db, store, "auth_password", hashedPassword)
	UpdateSetting(db, store, "force_password_change", "false")

	// SECURITY: Bump session version to invalidate all other sessions.
	// Only the current session gets the new version, so all others become stale.
	session := sessions.Default(c)
	session.Set("force_password_change", false)
	if err := signOutOthers(c); err != nil {
		logger.Log.WithError(err).Error("Password changed, but other sessions could not be signed out")
		session.Save()
	}

	c.Redirect(http.StatusFound, "/")
}

// ---------------------------------------------------------------------------
// Auth middleware
// ---------------------------------------------------------------------------

// AuthMiddlewareApi returns middleware that validates either an X-API-KEY
// header or an active session before allowing access to API routes.
func AuthMiddlewareApi() gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := c.GetHeader("X-API-KEY")

		if apiKey != "" {
			// Validate the incoming key against the stored hashes. VerifyAPIKey
			// narrows to candidate rows by prefix, handles bcrypt (preferred),
			// legacy SHA-256, and plaintext matches, and records last_used.
			db := DBFromContext(c)

			key, err := VerifyAPIKey(db, apiKey)
			if err != nil {
				logger.Log.WithError(err).Error("Error validating API key")
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
					"error": "Could not validate API key",
				})
				return
			}
			if key == nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
					"error": "Invalid API key",
				})
				return
			}
			c.Set(contextKeyAPIKey, key)

		} else if !SessionLoggedIn(c) {
			// If no API key is provided, the session must be logged in
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "API key or session required",
			})
			return
		}

		c.Next()
	}
}

// contextKeyAPIKey is where AuthMiddlewareApi stores the *AuthenticatedKey of
// a request authenticated by API key. Session-authenticated requests have none.
const contextKeyAPIKey = "api_key"

// APIKeyFromContext returns the key that authenticated this request, or nil
// when the request was authenticated by a browser session.
func APIKeyFromContext(c *gin.Context) *AuthenticatedKey {
	if v, ok := c.Get(contextKeyAPIKey); ok {
		if key, ok := v.(*AuthenticatedKey); ok {
			return key
		}
	}
	return nil
}

// RequireKeyScope rejects requests authenticated by an API key that lacks the
// required scope, with 403 and code insufficient_scope. Requests authenticated
// by a browser session pass: a logged-in user can already do everything. Use
// it after AuthMiddlewareApi.
func RequireKeyScope(required scope.Scope) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := APIKeyFromContext(c)
		if key != nil && !key.Scopes.Allows(required) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error":    T(c, "api_insufficient_scope"),
				"code":     "insufficient_scope",
				"required": string(required),
			})
			return
		}
		c.Next()
	}
}

// AuthMiddleware returns middleware that enforces session-based authentication
// for browser routes. Redirects to /login if not authenticated or if the
// session version is stale (e.g. after a password change).
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !SessionLoggedIn(c) {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}

		c.Next()
	}
}

// ForcePasswordChangeMiddleware returns middleware that redirects to
// /change-password if the session flag is set, except when the user is
// already on that page.
func ForcePasswordChangeMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		session := sessions.Default(c)
		forcePasswordChange := session.Get("force_password_change")

		// Allow access to /change-password (both GET and POST) if force password change is required
		if forcePasswordChange != nil && forcePasswordChange.(bool) {
			if c.FullPath() != "/change-password" {
				c.Redirect(http.StatusFound, "/change-password")
				c.Abort()
				return
			}
		}

		c.Next()
	}
}

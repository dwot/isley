// Package twofactor is the second step of the admin login: codes from an
// authenticator app (TOTP, RFC 6238), and single-use recovery codes for when
// the app is out of reach.
package twofactor

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"strings"
	"time"

	"github.com/pquerna/otp/hotp"
	"github.com/pquerna/otp/totp"
)

const (
	// RecoveryCodes is how many recovery codes are made at once.
	RecoveryCodes = 10

	stepSeconds = 30
	codeDigits  = 6
	// recoveryBytes is the randomness in a recovery code. 80 bits can't be
	// guessed, which is why a plain SHA-256 is enough to store them.
	recoveryBytes = 10
	qrSize        = 240
	qrMargin      = 24
)

var (
	// ErrBadCode means the code is wrong, expired or already used.
	ErrBadCode = errors.New("twofactor: wrong or used code")
	// ErrOff means two-factor authentication is not on.
	ErrOff = errors.New("twofactor: not enabled")
	// ErrOn means it is already on, so it can't be set up again.
	ErrOn = errors.New("twofactor: already enabled")
	// ErrNoSetup means the setup being confirmed isn't the current one.
	ErrNoSetup = errors.New("twofactor: no such setup in progress")
)

// Status says whether the second step is on.
type Status struct {
	Enabled       bool
	RecoveryCodes int // unused ones
}

// Setup is what an authenticator app needs: the QR code as a PNG, and the
// same secret to type in by hand.
type Setup struct {
	Secret string
	QR     []byte
}

// GetStatus reads whether the second step is on.
func GetStatus(ctx context.Context, db *sql.DB) (Status, error) {
	var st Status
	err := db.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(*) FROM two_factor WHERE enabled = 1),
		       (SELECT COUNT(*) FROM two_factor_recovery_code)`).Scan(&st.Enabled, &st.RecoveryCodes)
	if err != nil {
		return Status{}, fmt.Errorf("read two-factor status: %w", err)
	}
	return st, nil
}

// Begin stores a new secret, not yet in force, replacing one from a setup
// that was never confirmed.
func Begin(ctx context.Context, db *sql.DB, account string) (Setup, error) {
	secret := make([]byte, 20)
	if _, err := rand.Read(secret); err != nil {
		return Setup{}, err
	}
	setup, err := newSetup(secret, account)
	if err != nil {
		return Setup{}, err
	}
	changed, err := affected(db.ExecContext(ctx, `
		INSERT INTO two_factor (id, secret, enabled, last_step) VALUES (1, $1, 0, 0)
		ON CONFLICT (id) DO UPDATE SET secret = excluded.secret, last_step = 0
		WHERE two_factor.enabled = 0`, setup.Secret))
	if err != nil {
		return Setup{}, fmt.Errorf("save two-factor setup: %w", err)
	}
	if !changed {
		return Setup{}, ErrOn
	}
	return setup, nil
}

// Resume draws the setup in progress again, after a mistyped code. secret is
// the one the page was showing: the caller has to know it already.
func Resume(ctx context.Context, db *sql.DB, secret, account string) (Setup, error) {
	if err := checkPending(ctx, db, secret); err != nil {
		return Setup{}, err
	}
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		return Setup{}, err
	}
	return newSetup(raw, account)
}

// Enable turns the second step on, once code shows that the app has the
// secret. It returns the recovery codes, which can't be read again.
func Enable(ctx context.Context, db *sql.DB, secret, code string, now time.Time) ([]string, error) {
	if err := checkPending(ctx, db, secret); err != nil {
		return nil, err
	}
	step, ok := matchStep(secret, normalize(code), now)
	if !ok {
		return nil, ErrBadCode
	}
	return replaceRecoveryCodes(ctx, db, func(tx *sql.Tx) error {
		changed, err := affected(tx.ExecContext(ctx,
			`UPDATE two_factor SET enabled = 1, last_step = $1 WHERE id = 1 AND enabled = 0 AND secret = $2`, step, secret))
		if err == nil && !changed {
			err = ErrNoSetup
		}
		return err
	})
}

// Verify accepts a code from the app or a recovery code, and uses it up.
func Verify(ctx context.Context, db *sql.DB, code string, now time.Time) error {
	var secret string
	err := db.QueryRowContext(ctx, `SELECT secret FROM two_factor WHERE id = 1 AND enabled = 1`).Scan(&secret)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrOff
	}
	if err != nil {
		return fmt.Errorf("read two-factor secret: %w", err)
	}

	// Each branch checks and uses up the code in one statement, so two
	// requests with the same code can't both pass.
	var changed bool
	if IsAppCode(code) {
		step, ok := matchStep(secret, normalize(code), now)
		if !ok {
			return ErrBadCode
		}
		changed, err = affected(db.ExecContext(ctx,
			`UPDATE two_factor SET last_step = $1 WHERE id = 1 AND enabled = 1 AND last_step < $1`, step))
	} else {
		changed, err = affected(db.ExecContext(ctx,
			`DELETE FROM two_factor_recovery_code WHERE code_hash = $1`, hashRecoveryCode(code)))
	}
	if err != nil {
		return fmt.Errorf("use two-factor code: %w", err)
	}
	if !changed {
		return ErrBadCode
	}
	return nil
}

// NewRecoveryCodes replaces every recovery code with new ones.
func NewRecoveryCodes(ctx context.Context, db *sql.DB) ([]string, error) {
	return replaceRecoveryCodes(ctx, db, func(*sql.Tx) error { return nil })
}

// Disable turns the second step off and forgets the secret and the recovery
// codes. It reports whether it was on.
func Disable(ctx context.Context, db *sql.DB) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM two_factor_recovery_code`); err != nil {
		return false, fmt.Errorf("delete recovery codes: %w", err)
	}
	wasOn, err := affected(tx.ExecContext(ctx, `DELETE FROM two_factor WHERE enabled = 1`))
	if err != nil {
		return false, fmt.Errorf("delete two-factor secret: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM two_factor`); err != nil {
		return false, fmt.Errorf("delete two-factor secret: %w", err)
	}
	return wasOn, tx.Commit()
}

// IsAppCode reports whether code has the form of an authenticator app's
// code: anything else is taken for a recovery code.
func IsAppCode(code string) bool {
	code = normalize(code)
	if len(code) != codeDigits {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func newSetup(secret []byte, account string) (Setup, error) {
	if account == "" {
		account = "admin"
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Isley", AccountName: account, Secret: secret})
	if err != nil {
		return Setup{}, fmt.Errorf("make two-factor key: %w", err)
	}
	img, err := key.Image(qrSize, qrSize)
	if err != nil {
		return Setup{}, fmt.Errorf("draw two-factor QR code: %w", err)
	}
	// Scanners need a light margin, and the page behind it may be dark.
	framed := image.NewRGBA(image.Rect(0, 0, qrSize+2*qrMargin, qrSize+2*qrMargin))
	draw.Draw(framed, framed.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(framed, img.Bounds().Add(image.Pt(qrMargin, qrMargin)), img, img.Bounds().Min, draw.Src)
	var qr bytes.Buffer
	if err := png.Encode(&qr, framed); err != nil {
		return Setup{}, fmt.Errorf("draw two-factor QR code: %w", err)
	}
	return Setup{Secret: key.Secret(), QR: qr.Bytes()}, nil
}

func checkPending(ctx context.Context, db *sql.DB, secret string) error {
	var pending string
	err := db.QueryRowContext(ctx, `SELECT secret FROM two_factor WHERE id = 1 AND enabled = 0`).Scan(&pending)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoSetup
	}
	if err != nil {
		return fmt.Errorf("read two-factor setup: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(pending), []byte(secret)) != 1 {
		return ErrNoSetup
	}
	return nil
}

// matchStep finds the time step code belongs to: the current one, or one
// either side for clocks that are a little off.
func matchStep(secret, code string, now time.Time) (int64, bool) {
	current := now.Unix() / stepSeconds
	for _, step := range []int64{current, current - 1, current + 1} {
		want, err := hotp.GenerateCode(secret, uint64(step))
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func replaceRecoveryCodes(ctx context.Context, db *sql.DB, first func(*sql.Tx) error) ([]string, error) {
	codes := make([]string, RecoveryCodes)
	for i := range codes {
		raw := make([]byte, recoveryBytes)
		if _, err := rand.Read(raw); err != nil {
			return nil, err
		}
		s := strings.ToLower(base32.StdEncoding.EncodeToString(raw))
		codes[i] = s[:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:]
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := first(tx); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM two_factor_recovery_code`); err != nil {
		return nil, fmt.Errorf("replace recovery codes: %w", err)
	}
	for _, code := range codes {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO two_factor_recovery_code (code_hash) VALUES ($1)`, hashRecoveryCode(code)); err != nil {
			return nil, fmt.Errorf("replace recovery codes: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("replace recovery codes: %w", err)
	}
	return codes, nil
}

// normalize drops what people add when typing a code: spaces, dashes, case.
func normalize(code string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code)))
}

func hashRecoveryCode(code string) string {
	sum := sha256.Sum256([]byte(normalize(code)))
	return hex.EncodeToString(sum[:])
}

// affected reports whether a statement changed any row.
func affected(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

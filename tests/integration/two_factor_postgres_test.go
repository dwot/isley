//go:build integration_postgres

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/require"

	"isley/tests/testutil"
	"isley/twofactor"
)

// TestTwoFactor_Postgres runs every statement of the twofactor package on
// PostgreSQL; the login flow over it is tested on SQLite.
func TestTwoFactor_Postgres(t *testing.T) {
	t.Parallel()
	ctx, db, now := context.Background(), testutil.NewTestPostgresDB(t), time.Now()
	code := func(secret string, at time.Time) string {
		c, err := totp.GenerateCode(secret, at)
		require.NoError(t, err)
		return c
	}

	require.ErrorIs(t, twofactor.Verify(ctx, db, "123456", now), twofactor.ErrOff)
	_, err := twofactor.Begin(ctx, db, "admin")
	require.NoError(t, err)
	setup, err := twofactor.Begin(ctx, db, "admin")
	require.NoError(t, err, "an unconfirmed setup is replaced")
	_, err = twofactor.Resume(ctx, db, setup.Secret, "admin")
	require.NoError(t, err)
	st, err := twofactor.GetStatus(ctx, db)
	require.NoError(t, err)
	require.False(t, st.Enabled)

	_, err = twofactor.Enable(ctx, db, setup.Secret, code(setup.Secret, now), now)
	require.NoError(t, err)
	_, err = twofactor.Begin(ctx, db, "admin")
	require.ErrorIs(t, err, twofactor.ErrOn)

	require.ErrorIs(t, twofactor.Verify(ctx, db, code(setup.Secret, now), now), twofactor.ErrBadCode)
	later := now.Add(time.Minute)
	require.NoError(t, twofactor.Verify(ctx, db, code(setup.Secret, later), later))

	codes, err := twofactor.NewRecoveryCodes(ctx, db)
	require.NoError(t, err)
	require.NoError(t, twofactor.Verify(ctx, db, codes[0], later))
	require.ErrorIs(t, twofactor.Verify(ctx, db, codes[0], later), twofactor.ErrBadCode)
	st, err = twofactor.GetStatus(ctx, db)
	require.NoError(t, err)
	require.Equal(t, twofactor.Status{Enabled: true, RecoveryCodes: twofactor.RecoveryCodes - 1}, st)

	wasOn, err := twofactor.Disable(ctx, db)
	require.NoError(t, err)
	require.True(t, wasOn)
	wasOn, err = twofactor.Disable(ctx, db)
	require.NoError(t, err)
	require.False(t, wasOn)
}

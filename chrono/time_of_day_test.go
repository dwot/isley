package chrono_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/chrono"
)

func tod(t *testing.T, s string) chrono.TimeOfDay {
	t.Helper()
	v, err := chrono.ParseTimeOfDay(s)
	require.NoError(t, err)
	return v
}

func TestParseTimeOfDay(t *testing.T) {
	t.Parallel()
	assert.Equal(t, chrono.TimeOfDay(0), tod(t, "00:00"))
	assert.Equal(t, chrono.TimeOfDay(23*60+59), tod(t, "23:59"))
	for _, bad := range []string{"", "6:00", "24:00", "12:60", "06:00:00", "6 pm", "18.00"} {
		_, err := chrono.ParseTimeOfDay(bad)
		assert.Error(t, err, "%q", bad)
	}
}

func TestTimeOfDay_Within(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		at, from, to string
		want         bool
	}{
		{"06:00", "06:00", "18:00", true},
		{"17:59", "06:00", "18:00", true},
		{"18:00", "06:00", "18:00", false},
		{"05:59", "06:00", "18:00", false},
		// Past midnight.
		{"18:00", "18:00", "12:00", true},
		{"23:59", "18:00", "12:00", true},
		{"00:00", "18:00", "12:00", true},
		{"11:59", "18:00", "12:00", true},
		{"12:00", "18:00", "12:00", false},
		{"17:59", "18:00", "12:00", false},
		// Up to midnight.
		{"23:59", "06:00", "00:00", true},
		{"00:00", "06:00", "00:00", false},
	} {
		assert.Equal(t, tc.want, tod(t, tc.at).Within(tod(t, tc.from), tod(t, tc.to)), "%+v", tc)
	}
}

func TestTimeOfDayOf_UsesTheZoneOfT(t *testing.T) {
	t.Parallel()
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	at := time.Date(2026, 7, 1, 3, 30, 0, 0, time.UTC)
	assert.Equal(t, tod(t, "03:30"), chrono.TimeOfDayOf(at))
	assert.Equal(t, tod(t, "23:30"), chrono.TimeOfDayOf(at.In(ny)))
}

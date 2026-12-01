package service_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"isley/service"
)

var t0 = time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)

// series makes a reading a minute from t0 for each value.
func series(values ...float64) []service.MoistureReading {
	out := make([]service.MoistureReading, len(values))
	for i, v := range values {
		out[i] = service.MoistureReading{At: t0.Add(time.Duration(i) * time.Minute), Value: v}
	}
	return out
}

// drying is n minutes losing `rate` points a minute from start.
func drying(start, rate float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = start - rate*float64(i)
	}
	return out
}

func TestDetectRises_Watering(t *testing.T) {
	t.Parallel()
	values := append(drying(30, 0.01, 180), drying(48, 0.01, 180)...) // +18 at minute 180
	rises := service.DetectRises(series(values...), service.DetectorConfig{})
	require.Len(t, rises, 1)
	r := rises[0]
	assert.Equal(t, t0.Add(180*time.Minute), r.At, "starts in the bucket the water went in")
	// From the dried-down low (28.3) to the first bucket after (48.0).
	assert.InDelta(t, 19.7, r.Rise(), 0.2)
	assert.True(t, !r.DetectedAt.Before(r.At))
}

func TestDetectRises_DryingAndNoiseAreNotWaterings(t *testing.T) {
	t.Parallel()
	values := drying(40, 0.02, 600)
	for i := range values {
		values[i] += 2 * math.Sin(float64(i)) // ±2 points of jitter
	}
	assert.Empty(t, service.DetectRises(series(values...), service.DetectorConfig{}))
}

func TestDetectRises_ComingBackFromAGapIsNotAWatering(t *testing.T) {
	t.Parallel()
	before := series(drying(30, 0.01, 120)...)
	// Offline for two hours, back 20 points higher (re-seated probe).
	var after []service.MoistureReading
	for i, v := range drying(50, 0.01, 120) {
		after = append(after, service.MoistureReading{At: t0.Add(time.Duration(240+i) * time.Minute), Value: v})
	}
	assert.Empty(t, service.DetectRises(append(before, after...), service.DetectorConfig{}))
}

func TestDetectRises_CooldownMergesASecondPour(t *testing.T) {
	t.Parallel()
	values := append(drying(30, 0, 120), drying(42, 0, 40)...) // first pour
	values = append(values, drying(55, 0, 200)...)             // topped up 40 min later
	values = append(values, drying(55, 0, 600)...)
	rises := service.DetectRises(series(values...), service.DetectorConfig{})
	require.Len(t, rises, 1)
	assert.InDelta(t, 25, rises[0].Rise(), 1, "the peak includes the top-up")

	// With no cooldown to speak of, both pours count.
	rises = service.DetectRises(series(values...), service.DetectorConfig{Cooldown: time.Minute})
	assert.Len(t, rises, 2)
}

func TestDetectRises_ThresholdIsTunable(t *testing.T) {
	t.Parallel()
	values := append(drying(30, 0, 120), drying(36, 0, 120)...) // +6: a light top-up
	assert.Empty(t, service.DetectRises(series(values...), service.DetectorConfig{}))
	assert.Len(t, service.DetectRises(series(values...), service.DetectorConfig{MinRise: 5}), 1)
}

func TestDetectRises_ProbeBackInTheSoilIsNotAWatering(t *testing.T) {
	t.Parallel()
	// Out of the soil after a harvest (reads 0 for hours), then pushed into
	// a fresh pot.
	values := append(drying(0, 0, 300), drying(55, 0.01, 300)...)
	assert.Empty(t, service.DetectRises(series(values...), service.DetectorConfig{}))
}

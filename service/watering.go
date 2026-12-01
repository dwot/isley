package service

import (
	"math"
	"sort"
	"time"
)

// Watering detection: a watering or feeding shows up on a soil-moisture
// probe as a jump of 10-35 points within minutes, then a slow decay. See
// planning/moisture-watering-detection.md.
//
// DetectRises is the whole detector. It is a pure function over one
// probe's readings so the backtest (cmd/watering-backtest), the unit tests
// and the live job all run the same code.

// MoistureReading is one soil-moisture reading.
type MoistureReading struct {
	At    time.Time
	Value float64
}

// DetectorConfig tunes DetectRises. Zero fields take the defaults in
// DefaultDetectorConfig.
type DetectorConfig struct {
	// Bucket averages readings into steps this long, smoothing noise.
	Bucket time.Duration
	// MinRise is how many points a bucket must sit above the lowest
	// bucket in the Window before it to count as a rise.
	MinRise float64
	// Window is how far back a rise looks for its starting point.
	Window time.Duration
	// MaxGap is the longest gap between buckets allowed inside the
	// window. A probe that comes back from offline at a different
	// reading is not a watering.
	MaxGap time.Duration
	// Cooldown merges rises closer than this into one event: water,
	// wait, water again is one watering.
	Cooldown time.Duration
	// Settle is how long after the rise starts to look for its peak.
	Settle time.Duration
	// MinValid: readings at or below it are a probe out of the soil (a
	// WH51 lying on the bench reads 0) and count as missing, so pushing a
	// probe back into a pot is not a watering.
	MinValid float64
}

// DefaultDetectorConfig is the tuning the backtest settled on (see the
// plan's evidence section).
func DefaultDetectorConfig() DetectorConfig {
	return DetectorConfig{
		Bucket:   10 * time.Minute,
		MinRise:  8,
		Window:   60 * time.Minute,
		MaxGap:   30 * time.Minute,
		Cooldown: 6 * time.Hour,
		Settle:   60 * time.Minute,
		MinValid: 1,
	}
}

func (c DetectorConfig) withDefaults() DetectorConfig {
	d := DefaultDetectorConfig()
	if c.Bucket > 0 {
		d.Bucket = c.Bucket
	}
	if c.MinRise > 0 {
		d.MinRise = c.MinRise
	}
	if c.Window > 0 {
		d.Window = c.Window
	}
	if c.MaxGap > 0 {
		d.MaxGap = c.MaxGap
	}
	if c.Cooldown > 0 {
		d.Cooldown = c.Cooldown
	}
	if c.Settle > 0 {
		d.Settle = c.Settle
	}
	if c.MinValid > 0 {
		d.MinValid = c.MinValid
	}
	return d
}

// MoistureRise is one detected watering on a probe.
type MoistureRise struct {
	// At is the start of the first bucket above the starting point: about
	// when the water went in.
	At time.Time
	// Before is the lowest bucket average in the window before the rise;
	// After is the highest within Settle of At.
	Before, After float64
	// DetectedAt is the start of the bucket that crossed MinRise: the
	// earliest a live detector could have known.
	DetectedAt time.Time
}

// Rise is After - Before, in moisture points.
func (r MoistureRise) Rise() float64 { return r.After - r.Before }

type moistureBucket struct {
	start time.Time
	avg   float64
}

func bucketize(readings []MoistureReading, size time.Duration) []moistureBucket {
	if len(readings) == 0 {
		return nil
	}
	sorted := append([]MoistureReading(nil), readings...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })
	var out []moistureBucket
	var cur time.Time
	var sum float64
	var n int
	flush := func() {
		if n > 0 {
			out = append(out, moistureBucket{start: cur, avg: sum / float64(n)})
		}
	}
	for _, r := range sorted {
		start := r.At.Truncate(size)
		if n == 0 || !start.Equal(cur) {
			flush()
			cur, sum, n = start, 0, 0
		}
		sum += r.Value
		n++
	}
	flush()
	return out
}

// DetectRises finds the waterings in one probe's readings, oldest first.
// Readings needn't be sorted.
func DetectRises(readings []MoistureReading, cfg DetectorConfig) []MoistureRise {
	cfg = cfg.withDefaults()
	valid := make([]MoistureReading, 0, len(readings))
	for _, r := range readings {
		if r.Value > cfg.MinValid {
			valid = append(valid, r)
		}
	}
	buckets := bucketize(valid, cfg.Bucket)
	var out []MoistureRise
	var last time.Time
	// floor is the first bucket a new rise may start from: once a rise is
	// found, the buckets still sitting above its old low must not count as
	// more rises.
	floor := 0
	for i := 1; i < len(buckets); i++ {
		b := buckets[i]
		// The lowest bucket in the window before this one, and whether the
		// window has no gap longer than MaxGap (including up to this bucket).
		low, lowAt := math.Inf(1), -1
		continuous := true
		for j := i - 1; j >= floor && b.start.Sub(buckets[j].start) <= cfg.Window; j-- {
			if buckets[j+1].start.Sub(buckets[j].start) > cfg.MaxGap {
				continuous = false
				break
			}
			if buckets[j].avg < low {
				low, lowAt = buckets[j].avg, j
			}
		}
		if !continuous || lowAt < 0 || b.avg-low < cfg.MinRise {
			continue
		}
		if !last.IsZero() && b.start.Sub(last) < cfg.Cooldown {
			continue
		}
		start := buckets[lowAt+1].start
		peak := b.avg
		for k := i; k < len(buckets) && buckets[k].start.Sub(start) <= cfg.Settle; k++ {
			peak = math.Max(peak, buckets[k].avg)
		}
		out = append(out, MoistureRise{At: start, Before: low, After: peak, DetectedAt: b.start})
		last = b.start
		floor = i
	}
	return out
}

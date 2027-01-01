package service

import (
	"fmt"
	"math"
)

// Flowering types of a strain.
const (
	// FloweringPhotoperiod strains flower when the nights get long.
	FloweringPhotoperiod = "photoperiod"
	// FloweringFast strains do too, but finish a week or two sooner.
	FloweringFast = "fast"
	// FloweringAuto strains flower on age rather than light.
	FloweringAuto = "auto"
)

func floweringType(autoflower, fast bool) string {
	switch {
	case autoflower:
		return FloweringAuto
	case fast:
		return FloweringFast
	default:
		return FloweringPhotoperiod
	}
}

func checkFloweringType(v *Validation, value string) {
	switch value {
	case FloweringPhotoperiod, FloweringFast, FloweringAuto:
	default:
		v.Add("flowering_type", "must be photoperiod, fast or auto")
	}
}

// setFloweringType sets the type together with the Autoflower flag, which
// always agrees with it.
func (st *Strain) setFloweringType(value string) {
	st.FloweringType = value
	st.Autoflower = value == FloweringAuto
}

// PercentRange is a cannabinoid content in percent. A nil bound is not
// known; with only one bound known, that one is the value.
type PercentRange struct {
	Min *float64
	Max *float64
}

// checkPercentRange checks r, rounding it to two decimals in place. Its
// problems go to <name>_min and <name>_max.
func checkPercentRange(v *Validation, name string, r *PercentRange) {
	check := func(field string, p *float64) *float64 {
		if p == nil {
			return nil
		}
		if !(*p >= 0 && *p <= 100) { // NaN fails too
			v.Add(field, "must be from 0 to 100")
			return p
		}
		rounded := math.Round(*p*100) / 100
		return &rounded
	}
	r.Min = check(name+"_min", r.Min)
	r.Max = check(name+"_max", r.Max)
	if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
		v.Add(name+"_max", fmt.Sprintf("must not be below %s_min", name))
	}
}

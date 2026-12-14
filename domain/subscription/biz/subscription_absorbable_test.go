package biz

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestComputeAbsorbablePure_DailyCapConsumed(t *testing.T) {
	cap := func(v float64) *float64 { return &v }
	r := ComputeAbsorbablePure(AbsorbableWindow{
		DailyUsageUSD: 4.5,
		DailyLimit:    cap(5.0),
	}, 1.0, 0.0)
	assert.InDelta(t, 0.5, r.AbsorbableUSD, 1e-9)
}

func TestComputeAbsorbablePure_WeeklyConstrains(t *testing.T) {
	cap := func(v float64) *float64 { return &v }
	r := ComputeAbsorbablePure(AbsorbableWindow{
		DailyUsageUSD:   0,
		WeeklyUsageUSD:  100,
		MonthlyUsageUSD: 0,
		DailyLimit:      cap(1000),
		WeeklyLimit:     cap(105),
		MonthlyLimit:    cap(1000),
	}, 1.0, 0.0)
	// 105 - 100 = 5 USD left this week.
	assert.InDelta(t, 5.0, r.AbsorbableUSD, 1e-9)
}

func TestComputeAbsorbablePure_Multiplier(t *testing.T) {
	cap := func(v float64) *float64 { return &v }
	r := ComputeAbsorbablePure(AbsorbableWindow{
		DailyUsageUSD: 0,
		DailyLimit:    cap(20),
	}, 0.5, 0.0)
	// 20 accounting / 0.5 = 40 original.
	assert.InDelta(t, 40.0, r.AbsorbableUSD, 1e-9)
}

func TestComputeAbsorbablePure_FrozenSubtraction(t *testing.T) {
	cap := func(v float64) *float64 { return &v }
	r := ComputeAbsorbablePure(AbsorbableWindow{
		DailyUsageUSD: 1.0,
		DailyLimit:    cap(10),
	}, 1.0, 3.0)
	assert.InDelta(t, 6.0, r.AbsorbableUSD, 1e-9)
}

func TestComputeAbsorbablePure_NoLimit(t *testing.T) {
	r := ComputeAbsorbablePure(AbsorbableWindow{}, 1.0, 0.0)
	assert.True(t, math.IsInf(r.AbsorbableUSD, 1), "uncapped subscription should have infinite absorbable quota")
}

func TestComputeAbsorbablePure_FullyConsumed(t *testing.T) {
	cap := func(v float64) *float64 { return &v }
	r := ComputeAbsorbablePure(AbsorbableWindow{
		DailyUsageUSD: 5.0,
		DailyLimit:    cap(5.0),
	}, 1.0, 0.0)
	assert.Equal(t, 0.0, r.AbsorbableUSD)
}

func TestAbsorbableFixedPointAtBindingQuota(t *testing.T) {
	for _, tc := range []struct {
		limit, used, frozen, rate float64
		want                      int64
	}{
		{0.0209, 0, 0, 1, 209},
		{0.0625, 0, 0, 1, 625},
		{0.15, 0.1, 0.0082, 2, 209},
		{0.15, 0.1, 0.00821, 2, 208},
		{0.15, 0.1, 0.00819, 2, 209},
	} {
		window := AbsorbableWindow{DailyLimit: &tc.limit, DailyUsageUSD: tc.used, FrozenDailyAccountingUSD: tc.frozen}
		if amount := ComputeAbsorbablePure(window, tc.rate, 0).AmountUnits(1000, 10000); amount != tc.want {
			t.Errorf("limit %g used %g frozen %g rate %g: got %d, want %d", tc.limit, tc.used, tc.frozen, tc.rate, amount, tc.want)
		}
	}
}

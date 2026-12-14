package biz

import (
	"github.com/shopspring/decimal"
	"math"
)

// Window accounting follows migration 048. Float fields are storage/API
// boundaries only; normalize their persisted precision before arithmetic.
const WindowScale int32 = 8

func WindowUSD(value float64) decimal.Decimal {
	return decimal.NewFromFloat(value).Round(WindowScale)
}

func ScaleWindowUSD(usd, multiplier float64) float64 {
	amount, _ := WindowUSD(usd).Mul(decimal.NewFromFloat(multiplier)).Round(WindowScale).Float64()
	return amount
}

func AddWindowUSD(used, delta float64) float64 {
	amount, _ := WindowUSD(used).Add(WindowUSD(delta)).Float64()
	return amount
}

// AbsorbableWindow captures the rolled state of a subscription's rolling
// window plus the matching group limits. It is the input to the
// ComputeAbsorbablePure function.
type AbsorbableWindow struct {
	DailyStart   int64
	WeeklyStart  int64
	MonthlyStart int64

	DailyUsageUSD   float64
	WeeklyUsageUSD  float64
	MonthlyUsageUSD float64

	DailyLimit   *float64
	WeeklyLimit  *float64
	MonthlyLimit *float64

	FrozenDailyAccountingUSD   float64
	FrozenWeeklyAccountingUSD  float64
	FrozenMonthlyAccountingUSD float64
}

// AbsorbableResult is the output of ComputeAbsorbablePure. The values are
// in the original (un-multiplied) USD. Use AmountUnits for wallet calculations.
type AbsorbableResult struct {
	// AbsorbableUSD is the maximum cost (in original USD) the next
	// request can absorb against the subscription without exceeding
	// any window's limit.
	AbsorbableUSD float64
	// DailyRemainingAccounting, WeeklyRemainingAccounting and
	// MonthlyRemainingAccounting are the per-window remaining quota
	// in accounting USD (limit - usage - frozen). The minimum of the
	// three divided by RateMultiplier is what becomes AbsorbableUSD.
	DailyRemainingAccounting   float64
	WeeklyRemainingAccounting  float64
	MonthlyRemainingAccounting float64
	// Multiplier is the rate multiplier that was applied; reported
	// back so callers can avoid recomputing it.
	Multiplier float64
	remaining  *decimal.Decimal
	rate       decimal.Decimal
}

// ComputeAbsorbablePure calculates the maximum USD (original, pre-
// multiplier) the next request can absorb against the subscription. It
// is a pure function: the caller is responsible for passing in the
// rolled subscription state (via RollUsageWindowsPure) and the
// aggregated frozen USD (sum of active reservation
// SubscriptionAmountUSD times the multiplier) so the calculation can
// happen inside the locked transaction without I/O.
//
// Unit conversion rules (see docs/design/subscription-priority-deduction-design.md
// 5.1):
//
//   - Limit/Usage/Frozen are all converted to the *accounting* USD
//     space (original USD * RateMultiplier) before subtraction so the
//     comparison is unit-consistent.
//   - The remaining amount is then divided by RateMultiplier to
//     return the answer in original USD so the caller can store
//     reservation.SubscriptionAmountUSD without any further
//     conversion.
func ComputeAbsorbablePure(window AbsorbableWindow, rateMultiplier float64, frozenAccountingUSD float64) AbsorbableResult {
	multiplier := rateMultiplier
	if multiplier <= 0 {
		multiplier = 1.0
	}
	frozenDaily := frozenAccountingUSD
	frozenWeekly := frozenAccountingUSD
	frozenMonthly := frozenAccountingUSD
	if window.FrozenDailyAccountingUSD != 0 || window.FrozenWeeklyAccountingUSD != 0 || window.FrozenMonthlyAccountingUSD != 0 {
		frozenDaily = window.FrozenDailyAccountingUSD
		frozenWeekly = window.FrozenWeeklyAccountingUSD
		frozenMonthly = window.FrozenMonthlyAccountingUSD
	}
	if math.IsNaN(multiplier) || math.IsInf(multiplier, 0) {
		return AbsorbableResult{remaining: new(decimal.Zero), rate: decimal.NewFromInt(1)}
	}
	result := AbsorbableResult{AbsorbableUSD: math.Inf(1), Multiplier: multiplier, rate: decimal.NewFromFloat(multiplier)}
	remainingAccounting := func(limit *float64, usage, frozen float64) float64 {
		if limit == nil || math.IsInf(*limit, 1) {
			return math.Inf(1)
		}
		remaining := decimal.Zero
		if !math.IsNaN(*limit) && !math.IsInf(*limit, 0) && !math.IsNaN(usage) &&
			!math.IsInf(usage, 0) && !math.IsNaN(frozen) && !math.IsInf(frozen, 0) {
			remaining = decimal.Max(decimal.Zero,
				decimal.NewFromFloat(*limit).Sub(WindowUSD(usage)).Sub(WindowUSD(frozen)))
		}
		if result.remaining == nil || remaining.LessThan(*result.remaining) {
			result.remaining = &remaining
		}
		value, _ := remaining.Float64()
		return value
	}
	result.DailyRemainingAccounting = remainingAccounting(window.DailyLimit, window.DailyUsageUSD, frozenDaily)
	result.WeeklyRemainingAccounting = remainingAccounting(window.WeeklyLimit, window.WeeklyUsageUSD, frozenWeekly)
	result.MonthlyRemainingAccounting = remainingAccounting(window.MonthlyLimit, window.MonthlyUsageUSD, frozenMonthly)
	if result.remaining != nil {
		result.AbsorbableUSD, _ = result.remaining.Div(result.rate).Float64()
	}
	return result

}

// AmountUnits floors the window's remaining quota in fixed-point amount units.
func (r AbsorbableResult) AmountUnits(cost, scale int64) int64 {
	if cost <= 0 || scale <= 0 {
		return 0
	}
	if r.remaining == nil {
		return cost
	}
	amount, _ := r.remaining.Mul(decimal.NewFromInt(scale)).QuoRem(r.rate, 0)
	return decimal.Min(amount, decimal.NewFromInt(cost)).IntPart()
}

// RollUsageWindowsPure is a thin wrapper around RollUsageWindows for use
// from the billing domain. The intent is to make it explicit that the
// billing side never writes back to the subscription row from this
// function (the write happens through RecordUsageForSubscriptionInTx).
func RollUsageWindowsPure(subscription *UserSubscription, now int64) *UserSubscription {
	return RollUsageWindows(subscription, now)
}

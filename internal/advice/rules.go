// Package advice implements Cartera's stability rule engine: a pure function
// that turns a few months of aggregate figures into severity-ranked
// suggestions. No DB access, so it is unit tested with plain fixtures.
package advice

import (
	"fmt"
	"sort"

	"cartera/internal/model"
)

const (
	SeverityAlta  = "alta"
	SeverityMedia = "media"
	SeverityInfo  = "info"
)

// Thresholds, named per the plan's rule table.
const (
	SavingsRateMinPercent  = 20.0
	EssentialMaxPercent    = 50.0
	DebtToIncomeMaxPercent = 36.0
	HighAPRThreshold       = 25.0
	EmergencyFundMonths    = 3
	OverBudgetStreakMonths = 3
	trendWindowMonths      = 3
)

// Suggestion is one stability card. Detail, when non-empty, is the single
// %s argument for Key's message (e.g. a debt name) — callers must pass it to
// i18n.T only when non-empty, since T applies fmt.Sprintf whenever any arg is
// given at all.
type Suggestion struct {
	Severity string
	Key      string
	WhyKey   string
	Detail   string
}

// CategoryMonth is one category's planned/actual figures for one month, used
// to detect an over-budget streak across consecutive months.
type CategoryMonth struct {
	CategoryID int64
	Planned    int64
	Actual     int64
}

// MonthSnapshot is one month's aggregate figures. Input.Months must be
// ordered oldest to newest; the last entry is treated as the current month.
type MonthSnapshot struct {
	Month             string
	IngresoTotal      int64
	Libre             int64
	CargaDeudaPercent float64
	EsencialActual    int64
	AhorroActual      int64
	Categories        []CategoryMonth
}

// Input is everything Evaluate needs to run every rule.
type Input struct {
	Months []MonthSnapshot
	Debts  []model.Debt
	// EmergencyFundCumulative is the all-time registrado total posted to the
	// "Fondo de emergencia" category (not just the trend window).
	EmergencyFundCumulative int64
	// NextMonthExpected is the total of status='esperado' expenses dated in
	// the month right after Months' last entry.
	NextMonthExpected int64
}

var severityRank = map[string]int{SeverityAlta: 0, SeverityMedia: 1, SeverityInfo: 2}

// Evaluate runs every rule and returns triggered suggestions ordered by
// severity (alta, media, info). Returns a single "all clear" info suggestion
// when nothing triggers, or when there isn't even one month of data.
func Evaluate(in Input) []Suggestion {
	if len(in.Months) == 0 {
		return []Suggestion{{Severity: SeverityInfo, Key: "advice.all_clear"}}
	}
	current := in.Months[len(in.Months)-1]
	window := lastN(in.Months, trendWindowMonths)

	var suggestions []Suggestion

	if current.Libre < 0 {
		suggestions = append(suggestions, Suggestion{Severity: SeverityAlta, Key: "advice.negative_libre", WhyKey: "advice.why.negative_libre"})
	}

	if current.CargaDeudaPercent > DebtToIncomeMaxPercent {
		suggestions = append(suggestions, Suggestion{Severity: SeverityAlta, Key: "advice.debt_to_income_high", WhyKey: "advice.why.debt_to_income_high"})
	}

	for _, d := range in.Debts {
		if d.Active && d.APR > HighAPRThreshold {
			suggestions = append(suggestions, Suggestion{
				Severity: SeverityAlta, Key: "advice.high_apr_debt", WhyKey: "advice.why.high_apr_debt",
				Detail: fmt.Sprintf("%s (%.1f%%)", d.Name, d.APR),
			})
		}
	}

	if current.IngresoTotal > 0 && pct(current.EsencialActual, current.IngresoTotal) > EssentialMaxPercent {
		suggestions = append(suggestions, Suggestion{Severity: SeverityMedia, Key: "advice.essential_overload", WhyKey: "advice.why.essential_overload"})
	}

	var sumAhorro, sumIngresoForAhorro, sumEsencial int64
	for _, m := range window {
		sumAhorro += m.AhorroActual
		sumIngresoForAhorro += m.IngresoTotal
		sumEsencial += m.EsencialActual
	}
	if sumIngresoForAhorro > 0 && pct(sumAhorro, sumIngresoForAhorro) < SavingsRateMinPercent {
		suggestions = append(suggestions, Suggestion{Severity: SeverityMedia, Key: "advice.savings_rate_low", WhyKey: "advice.why.savings_rate_low"})
	}

	var avgEsencial int64
	if len(window) > 0 {
		avgEsencial = sumEsencial / int64(len(window))
	}
	if in.EmergencyFundCumulative < int64(EmergencyFundMonths)*avgEsencial {
		suggestions = append(suggestions, Suggestion{Severity: SeverityMedia, Key: "advice.emergency_fund_thin", WhyKey: "advice.why.emergency_fund_thin"})
	}

	if hasOverBudgetStreak(in.Months, OverBudgetStreakMonths) {
		suggestions = append(suggestions, Suggestion{Severity: SeverityMedia, Key: "advice.over_budget_streak", WhyKey: "advice.why.over_budget_streak"})
	}

	if in.NextMonthExpected > current.Libre {
		suggestions = append(suggestions, Suggestion{Severity: SeverityMedia, Key: "advice.expected_pileup", WhyKey: "advice.why.expected_pileup"})
	}

	if len(suggestions) == 0 {
		return []Suggestion{{Severity: SeverityInfo, Key: "advice.all_clear"}}
	}

	sort.SliceStable(suggestions, func(i, j int) bool {
		return severityRank[suggestions[i].Severity] < severityRank[suggestions[j].Severity]
	})
	return suggestions
}

func pct(amount, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(amount) / float64(total) * 100
}

func lastN(months []MonthSnapshot, n int) []MonthSnapshot {
	if len(months) <= n {
		return months
	}
	return months[len(months)-n:]
}

// hasOverBudgetStreak reports whether any category was over budget
// (actual > planned) in every one of the trailing streakLen consecutive
// months. Requires at least streakLen months of data.
func hasOverBudgetStreak(months []MonthSnapshot, streakLen int) bool {
	if len(months) < streakLen {
		return false
	}
	window := months[len(months)-streakLen:]

	categoryIDs := make(map[int64]bool)
	for _, m := range window {
		for _, c := range m.Categories {
			categoryIDs[c.CategoryID] = true
		}
	}

	for id := range categoryIDs {
		allOver := true
		for _, m := range window {
			over := false
			for _, c := range m.Categories {
				if c.CategoryID == id && c.Actual > c.Planned {
					over = true
					break
				}
			}
			if !over {
				allOver = false
				break
			}
		}
		if allOver {
			return true
		}
	}
	return false
}

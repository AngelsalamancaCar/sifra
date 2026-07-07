package advice

import (
	"testing"

	"cartera/internal/model"
)

func hasKey(suggestions []Suggestion, key string) bool {
	for _, s := range suggestions {
		if s.Key == key {
			return true
		}
	}
	return false
}

func baseMonth(month string) MonthSnapshot {
	return MonthSnapshot{
		Month:             month,
		IngresoTotal:      3000000,
		Libre:             500000,
		CargaDeudaPercent: 10,
		EsencialActual:    1000000,
		AhorroActual:      900000, // 30% of income, comfortably above the 20% floor
	}
}

func TestEvaluateAllClearWhenNothingTriggers(t *testing.T) {
	result := Evaluate(Input{
		Months:                  []MonthSnapshot{baseMonth("2026-07")},
		EmergencyFundCumulative: 5000000, // above 3 * EsencialActual so that rule doesn't fire
	})
	if len(result) != 1 || result[0].Key != "advice.all_clear" {
		t.Fatalf("got %+v, want single all_clear suggestion", result)
	}
}

func TestEvaluateNoMonthsIsAllClear(t *testing.T) {
	result := Evaluate(Input{})
	if len(result) != 1 || result[0].Key != "advice.all_clear" {
		t.Fatalf("got %+v, want single all_clear suggestion", result)
	}
}

func TestEvaluateNegativeLibre(t *testing.T) {
	m := baseMonth("2026-07")
	m.Libre = -1
	result := Evaluate(Input{Months: []MonthSnapshot{m}})
	if !hasKey(result, "advice.negative_libre") {
		t.Errorf("expected advice.negative_libre, got %+v", result)
	}
	if result[0].Severity != SeverityAlta {
		t.Errorf("expected negative_libre to sort first as alta, got %+v", result[0])
	}
}

func TestEvaluateDebtToIncomeHigh(t *testing.T) {
	m := baseMonth("2026-07")
	m.CargaDeudaPercent = 40
	result := Evaluate(Input{Months: []MonthSnapshot{m}})
	if !hasKey(result, "advice.debt_to_income_high") {
		t.Errorf("expected advice.debt_to_income_high, got %+v", result)
	}
}

func TestEvaluateHighAPRDebt(t *testing.T) {
	result := Evaluate(Input{
		Months: []MonthSnapshot{baseMonth("2026-07")},
		Debts:  []model.Debt{{Name: "TarjetaCara", APR: 29.9, Active: true}},
	})
	if !hasKey(result, "advice.high_apr_debt") {
		t.Errorf("expected advice.high_apr_debt, got %+v", result)
	}
	for _, s := range result {
		if s.Key == "advice.high_apr_debt" && s.Detail == "" {
			t.Error("expected high_apr_debt suggestion to carry a Detail with the debt name/APR")
		}
	}
}

func TestEvaluateInactiveHighAPRDebtDoesNotTrigger(t *testing.T) {
	result := Evaluate(Input{
		Months: []MonthSnapshot{baseMonth("2026-07")},
		Debts:  []model.Debt{{Name: "Cerrada", APR: 29.9, Active: false}},
	})
	if hasKey(result, "advice.high_apr_debt") {
		t.Errorf("inactive debt should not trigger high_apr_debt, got %+v", result)
	}
}

func TestEvaluateEssentialOverload(t *testing.T) {
	m := baseMonth("2026-07")
	m.EsencialActual = 2000000 // 66.7% of the 3,000,000 income
	result := Evaluate(Input{Months: []MonthSnapshot{m}})
	if !hasKey(result, "advice.essential_overload") {
		t.Errorf("expected advice.essential_overload, got %+v", result)
	}
}

func TestEvaluateSavingsRateLow(t *testing.T) {
	m := baseMonth("2026-07")
	m.AhorroActual = 100000 // ~3.3% of income, below the 20% floor
	result := Evaluate(Input{Months: []MonthSnapshot{m}})
	if !hasKey(result, "advice.savings_rate_low") {
		t.Errorf("expected advice.savings_rate_low, got %+v", result)
	}
}

func TestEvaluateEmergencyFundThin(t *testing.T) {
	m := baseMonth("2026-07") // EsencialActual = 1,000,000
	result := Evaluate(Input{
		Months:                  []MonthSnapshot{m},
		EmergencyFundCumulative: 500000, // needs >= 3 * 1,000,000
	})
	if !hasKey(result, "advice.emergency_fund_thin") {
		t.Errorf("expected advice.emergency_fund_thin, got %+v", result)
	}
}

func TestEvaluateEmergencyFundSufficientDoesNotTrigger(t *testing.T) {
	m := baseMonth("2026-07")
	result := Evaluate(Input{
		Months:                  []MonthSnapshot{m},
		EmergencyFundCumulative: 5000000, // well above 3 * 1,000,000
	})
	if hasKey(result, "advice.emergency_fund_thin") {
		t.Errorf("sufficient emergency fund should not trigger, got %+v", result)
	}
}

func TestEvaluateOverBudgetStreak(t *testing.T) {
	months := []MonthSnapshot{baseMonth("2026-05"), baseMonth("2026-06"), baseMonth("2026-07")}
	for i := range months {
		months[i].Categories = []CategoryMonth{{CategoryID: 8, Planned: 50000, Actual: 80000}}
	}
	result := Evaluate(Input{Months: months})
	if !hasKey(result, "advice.over_budget_streak") {
		t.Errorf("expected advice.over_budget_streak, got %+v", result)
	}
}

func TestEvaluateOverBudgetStreakBrokenDoesNotTrigger(t *testing.T) {
	months := []MonthSnapshot{baseMonth("2026-05"), baseMonth("2026-06"), baseMonth("2026-07")}
	months[0].Categories = []CategoryMonth{{CategoryID: 8, Planned: 50000, Actual: 80000}}
	months[1].Categories = []CategoryMonth{{CategoryID: 8, Planned: 50000, Actual: 30000}} // under budget, breaks the streak
	months[2].Categories = []CategoryMonth{{CategoryID: 8, Planned: 50000, Actual: 80000}}
	result := Evaluate(Input{Months: months})
	if hasKey(result, "advice.over_budget_streak") {
		t.Errorf("broken streak should not trigger, got %+v", result)
	}
}

func TestEvaluateExpectedPileup(t *testing.T) {
	m := baseMonth("2026-07")
	m.Libre = 100000
	result := Evaluate(Input{Months: []MonthSnapshot{m}, NextMonthExpected: 200000})
	if !hasKey(result, "advice.expected_pileup") {
		t.Errorf("expected advice.expected_pileup, got %+v", result)
	}
}

func TestEvaluateSeverityOrdering(t *testing.T) {
	m := baseMonth("2026-07")
	m.Libre = -1               // alta
	m.EsencialActual = 2000000 // media
	result := Evaluate(Input{Months: []MonthSnapshot{m}})
	if len(result) < 2 {
		t.Fatalf("expected at least 2 suggestions, got %+v", result)
	}
	if result[0].Severity != SeverityAlta {
		t.Errorf("first suggestion severity = %q, want alta", result[0].Severity)
	}
	for i := 1; i < len(result); i++ {
		if severityRank[result[i-1].Severity] > severityRank[result[i].Severity] {
			t.Errorf("suggestions not sorted by severity: %+v", result)
		}
	}
}

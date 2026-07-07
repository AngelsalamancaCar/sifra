// Package debt simulates multi-debt payoff plans (snowball and avalanche)
// month by month. Functions here are pure (no DB access) so they can be unit
// tested with known-answer fixtures.
package debt

import (
	"math"
	"sort"
)

const (
	StrategySnowball  = "snowball"
	StrategyAvalanche = "avalanche"
)

// maxSimulationMonths guards against an infinite loop when a plan can never
// pay off (payments never outpace interest).
const maxSimulationMonths = 1200 // 100 years

// Debt is the input to Simulate: a single account's balance, rate and
// contractual minimum payment (all money in centavos).
type Debt struct {
	ID         int64
	Name       string
	Balance    int64
	APR        float64 // annual percent, e.g. 29.9
	MinPayment int64
}

// PayoffEntry records when a debt was fully paid off during the simulation.
type PayoffEntry struct {
	DebtID       int64
	Name         string
	MonthPaidOff int
}

// Result is the outcome of simulating one strategy to completion (or to the
// point where it was found not to converge).
type Result struct {
	Order         []PayoffEntry // chronological payoff order
	Months        int           // months elapsed when the last debt reached 0; 0 if non-convergent
	TotalInterest int64         // centavos, summed across the whole simulation
	Converges     bool
}

// Simulate runs a monthly payoff simulation for strategy ("snowball" or
// "avalanche") given an extraPayment (centavos/month) on top of every debt's
// contractual minimum. Interest accrues on each active balance before
// payments are applied (balance * APR/12/100). Every month, minimum payments
// are made on all active debts; whatever is left of the fixed monthly budget
// (initial sum of all minimums, plus extraPayment — held constant for the
// whole run so a paid-off debt's freed minimum automatically becomes extra)
// cascades to the highest-priority active debt(s) for the chosen strategy.
func Simulate(debts []Debt, extraPayment int64, strategy string) Result {
	working := make([]Debt, len(debts))
	copy(working, debts)

	order := priorityOrder(working, strategy)

	var totalBudget int64
	for _, d := range working {
		totalBudget += d.MinPayment
	}
	totalBudget += extraPayment

	paidOff := make([]bool, len(working))
	remainingCount := len(working)
	var payoffLog []PayoffEntry
	var totalInterest int64
	month := 0

	for remainingCount > 0 && month < maxSimulationMonths {
		month++

		var monthInterest int64
		for i := range working {
			if working[i].Balance <= 0 {
				continue
			}
			interest := int64(math.Round(float64(working[i].Balance) * working[i].APR / 1200))
			working[i].Balance += interest
			monthInterest += interest
		}
		totalInterest += monthInterest

		if totalBudget <= monthInterest {
			return Result{Order: payoffLog, Months: 0, TotalInterest: totalInterest, Converges: false}
		}

		var minPaid int64
		for i := range working {
			if working[i].Balance <= 0 {
				continue
			}
			pay := min(working[i].MinPayment, working[i].Balance)
			working[i].Balance -= pay
			minPaid += pay
		}

		budget := totalBudget - minPaid
		for _, idx := range order {
			if budget <= 0 {
				break
			}
			if working[idx].Balance <= 0 {
				continue
			}
			pay := min(budget, working[idx].Balance)
			working[idx].Balance -= pay
			budget -= pay
		}

		for _, idx := range order {
			if !paidOff[idx] && working[idx].Balance <= 0 {
				paidOff[idx] = true
				remainingCount--
				payoffLog = append(payoffLog, PayoffEntry{
					DebtID:       working[idx].ID,
					Name:         working[idx].Name,
					MonthPaidOff: month,
				})
			}
		}
	}

	if remainingCount > 0 {
		return Result{Order: payoffLog, Months: 0, TotalInterest: totalInterest, Converges: false}
	}
	return Result{Order: payoffLog, Months: month, TotalInterest: totalInterest, Converges: true}
}

// priorityOrder returns indices into debts sorted by strategy: snowball
// targets the smallest balance first, avalanche the highest APR first. Ties
// break by ID for determinism.
func priorityOrder(debts []Debt, strategy string) []int {
	idx := make([]int, len(debts))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		da, db := debts[idx[a]], debts[idx[b]]
		if strategy == StrategyAvalanche {
			if da.APR != db.APR {
				return da.APR > db.APR
			}
		} else {
			if da.Balance != db.Balance {
				return da.Balance < db.Balance
			}
		}
		return da.ID < db.ID
	})
	return idx
}

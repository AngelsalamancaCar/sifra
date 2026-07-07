package debt

import "testing"

// The 4-debt example from "Personal Financial Planning Strategies.md":
// a $15,000 auto loan at 10%, a $5,000 student loan at 6%, a $500 minor
// credit card at 22%, and a $12,000 credit card at 29%.
func fourDebtExample() []Debt {
	return []Debt{
		{ID: 1, Name: "Auto", Balance: 1500000, APR: 10, MinPayment: 30000},
		{ID: 2, Name: "Estudiantil", Balance: 500000, APR: 6, MinPayment: 10000},
		{ID: 3, Name: "TarjetaChica", Balance: 50000, APR: 22, MinPayment: 2500},
		{ID: 4, Name: "TarjetaGrande", Balance: 1200000, APR: 29, MinPayment: 30000},
	}
}

func payoffIDOrder(entries []PayoffEntry) []int64 {
	ids := make([]int64, len(entries))
	for i, e := range entries {
		ids[i] = e.DebtID
	}
	return ids
}

func TestSimulateSnowballOrdersBySmallestBalanceFirst(t *testing.T) {
	result := Simulate(fourDebtExample(), 100000, StrategySnowball)
	if !result.Converges {
		t.Fatal("expected snowball plan to converge")
	}
	// Smallest balance first regardless of APR: 500 -> 5,000 -> 12,000 -> 15,000
	want := []int64{3, 2, 4, 1}
	got := payoffIDOrder(result.Order)
	if !equalInt64(got, want) {
		t.Errorf("snowball payoff order = %v, want %v", got, want)
	}
}

func TestSimulateAvalancheOrdersByHighestAPRFirst(t *testing.T) {
	result := Simulate(fourDebtExample(), 100000, StrategyAvalanche)
	if !result.Converges {
		t.Fatal("expected avalanche plan to converge")
	}
	// Highest APR first regardless of balance: 29% -> 22% -> 10% -> 6%
	want := []int64{4, 3, 1, 2}
	got := payoffIDOrder(result.Order)
	if !equalInt64(got, want) {
		t.Errorf("avalanche payoff order = %v, want %v", got, want)
	}
}

func TestAvalancheTotalInterestNeverExceedsSnowball(t *testing.T) {
	snowball := Simulate(fourDebtExample(), 100000, StrategySnowball)
	avalanche := Simulate(fourDebtExample(), 100000, StrategyAvalanche)
	if !snowball.Converges || !avalanche.Converges {
		t.Fatal("expected both plans to converge")
	}
	if avalanche.TotalInterest > snowball.TotalInterest {
		t.Errorf("avalanche total interest %d > snowball total interest %d, want avalanche <= snowball", avalanche.TotalInterest, snowball.TotalInterest)
	}
}

func TestSimulateNonConvergentWhenPaymentsDoNotCoverInterest(t *testing.T) {
	debts := []Debt{
		{ID: 1, Name: "Impagable", Balance: 100000000, APR: 36, MinPayment: 1000},
	}
	result := Simulate(debts, 0, StrategySnowball)
	if result.Converges {
		t.Fatal("expected non-convergent result when minimum payment does not cover monthly interest")
	}
}

func TestSimulateRolloverFreesUpExtraAfterFirstPayoff(t *testing.T) {
	// Two debts; once the tiny one is paid off, its minimum should roll into
	// the second one, finishing the combined plan faster than debt 2 would
	// take entirely on its own (i.e. faster than if debt 1's freed minimum
	// were simply dropped instead of rolled over).
	debts := []Debt{
		{ID: 1, Name: "Chica", Balance: 10000, APR: 12, MinPayment: 5000},
		{ID: 2, Name: "Grande", Balance: 1000000, APR: 12, MinPayment: 20000},
	}
	result := Simulate(debts, 0, StrategySnowball)
	if !result.Converges {
		t.Fatal("expected plan to converge")
	}
	if len(result.Order) != 2 {
		t.Fatalf("got %d payoff entries, want 2", len(result.Order))
	}

	solo := Simulate([]Debt{debts[1]}, 0, StrategySnowball)
	if !solo.Converges {
		t.Fatal("expected solo debt-2 plan to converge")
	}
	if result.Months >= solo.Months {
		t.Errorf("combined Months = %d, want fewer than solo debt-2 Months = %d (rollover should accelerate payoff)", result.Months, solo.Months)
	}
}

func TestHigherExtraPaymentNeverIncreasesMonths(t *testing.T) {
	low := Simulate(fourDebtExample(), 50000, StrategyAvalanche)
	high := Simulate(fourDebtExample(), 200000, StrategyAvalanche)
	if !low.Converges || !high.Converges {
		t.Fatal("expected both plans to converge")
	}
	if high.Months > low.Months {
		t.Errorf("higher extra payment took %d months, want <= %d months (lower extra)", high.Months, low.Months)
	}
}

func equalInt64(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

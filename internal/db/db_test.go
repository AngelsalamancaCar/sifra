package db

import (
	"path/filepath"
	"testing"
	"time"

	"cartera/internal/model"
)

func TestOpenSeedsOnFirstRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cartera.db")

	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	categories, err := ListCategories(conn)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if len(categories) != len(seedCategories) {
		t.Fatalf("got %d categories, want %d", len(categories), len(seedCategories))
	}

	lang, err := GetSetting(conn, "language")
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if lang != "es" {
		t.Fatalf("language setting = %q, want %q", lang, "es")
	}
}

func TestOpenDoesNotReseedOnRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cartera.db")

	conn1, err := Open(path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	conn1.Close()

	conn2, err := Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer conn2.Close()

	categories, err := ListCategories(conn2)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if len(categories) != len(seedCategories) {
		t.Fatalf("after restart: got %d categories, want %d (seed ran twice?)", len(categories), len(seedCategories))
	}

	var settingRows int
	if err := conn2.QueryRow(`SELECT COUNT(*) FROM settings WHERE key = 'language'`).Scan(&settingRows); err != nil {
		t.Fatalf("counting settings: %v", err)
	}
	if settingRows != 1 {
		t.Fatalf("settings row count for 'language' = %d, want 1", settingRows)
	}
}

func TestGetSettingMissingKeyReturnsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cartera.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	value, err := GetSetting(conn, "does-not-exist")
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if value != "" {
		t.Fatalf("GetSetting(missing) = %q, want empty string", value)
	}
}

func TestSetSettingUpserts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cartera.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	if err := SetSetting(conn, "language", "en"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	got, err := GetSetting(conn, "language")
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if got != "en" {
		t.Fatalf("language = %q, want %q", got, "en")
	}

	var rows int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM settings WHERE key = 'language'`).Scan(&rows); err != nil {
		t.Fatalf("counting settings: %v", err)
	}
	if rows != 1 {
		t.Fatalf("settings row count = %d, want 1 (upsert should not duplicate)", rows)
	}
}

func TestMaterializeMonthIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cartera.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	categories, err := ListCategories(conn)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	rentID, err := CreateRecurringExpense(conn, model.RecurringExpense{
		Name: "Renta", CategoryID: categories[0].ID, Amount: 800000, DayOfMonth: 1, Active: true,
	})
	if err != nil {
		t.Fatalf("CreateRecurringExpense: %v", err)
	}

	month := time.Now().Format("2006-01")

	if err := MaterializeMonth(conn, month); err != nil {
		t.Fatalf("first MaterializeMonth: %v", err)
	}
	if err := MaterializeMonth(conn, month); err != nil {
		t.Fatalf("second MaterializeMonth: %v", err)
	}

	expenses, err := ListExpensesByMonth(conn, month, 0, "")
	if err != nil {
		t.Fatalf("ListExpensesByMonth: %v", err)
	}
	var rentCount int
	for _, e := range expenses {
		if e.RecurringID != nil && *e.RecurringID == rentID {
			rentCount++
		}
	}
	if rentCount != 1 {
		t.Fatalf("rent materialized %d times, want exactly 1", rentCount)
	}
}

func TestMaterializeMonthStatusByPeriod(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cartera.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	categories, err := ListCategories(conn)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if _, err := CreateRecurringExpense(conn, model.RecurringExpense{
		Name: "Renta", CategoryID: categories[0].ID, Amount: 800000, DayOfMonth: 1, Active: true,
	}); err != nil {
		t.Fatalf("CreateRecurringExpense: %v", err)
	}

	currentMonth := time.Now().Format("2006-01")
	futureMonth := time.Now().AddDate(0, 2, 0).Format("2006-01")

	if err := MaterializeMonth(conn, currentMonth); err != nil {
		t.Fatalf("MaterializeMonth(current): %v", err)
	}
	if err := MaterializeMonth(conn, futureMonth); err != nil {
		t.Fatalf("MaterializeMonth(future): %v", err)
	}

	currentExpenses, err := ListExpensesByMonth(conn, currentMonth, 0, "")
	if err != nil {
		t.Fatalf("ListExpensesByMonth(current): %v", err)
	}
	if len(currentExpenses) != 1 || currentExpenses[0].Status != model.StatusRegistrado {
		t.Fatalf("current month expense status = %+v, want exactly 1 registrado", currentExpenses)
	}

	futureExpected, err := ListExpectedExpenses(conn, currentMonth)
	if err != nil {
		t.Fatalf("ListExpectedExpenses: %v", err)
	}
	var foundFuture bool
	for _, e := range futureExpected {
		if e.Month == futureMonth && e.Status == model.StatusEsperado {
			foundFuture = true
		}
	}
	if !foundFuture {
		t.Fatalf("expected future-month expense with status esperado, got %+v", futureExpected)
	}
}

func TestExpenseDebtPaymentAdjustsBalance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cartera.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	categories, err := ListCategories(conn)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	var debtCategoryID int64
	for _, c := range categories {
		if c.Bucket == model.BucketDeuda {
			debtCategoryID = c.ID
			break
		}
	}
	if debtCategoryID == 0 {
		t.Fatal("no seeded category with bucket 'deuda'")
	}

	debtID, err := CreateDebt(conn, model.Debt{Name: "Tarjeta", Balance: 1200000, APR: 29, MinPayment: 50000, Active: true})
	if err != nil {
		t.Fatalf("CreateDebt: %v", err)
	}

	expenseID, err := CreateExpense(conn, model.Expense{
		Date: "2026-07-05", Month: "2026-07", CategoryID: debtCategoryID, DebtID: &debtID,
		Description: "Pago tarjeta", Amount: 50000, Kind: model.KindNoProgramado, Status: model.StatusRegistrado,
	})
	if err != nil {
		t.Fatalf("CreateExpense: %v", err)
	}

	debt, err := GetDebt(conn, debtID)
	if err != nil {
		t.Fatalf("GetDebt: %v", err)
	}
	if debt.Balance != 1150000 {
		t.Fatalf("balance after payment = %d, want %d", debt.Balance, 1150000)
	}

	if err := DeleteExpense(conn, expenseID); err != nil {
		t.Fatalf("DeleteExpense: %v", err)
	}

	debt, err = GetDebt(conn, debtID)
	if err != nil {
		t.Fatalf("GetDebt after delete: %v", err)
	}
	if debt.Balance != 1200000 {
		t.Fatalf("balance after deleting payment = %d, want restored %d", debt.Balance, 1200000)
	}
}

func TestRegisterExpenseConvertsStatusAndAdjustsDebt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cartera.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	categories, err := ListCategories(conn)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	var debtCategoryID int64
	for _, c := range categories {
		if c.Bucket == model.BucketDeuda {
			debtCategoryID = c.ID
			break
		}
	}

	debtID, err := CreateDebt(conn, model.Debt{Name: "Tarjeta", Balance: 500000, APR: 29, MinPayment: 20000, Active: true})
	if err != nil {
		t.Fatalf("CreateDebt: %v", err)
	}

	expenseID, err := CreateExpense(conn, model.Expense{
		Date: "2026-08-05", Month: "2026-08", CategoryID: debtCategoryID, DebtID: &debtID,
		Description: "Pago futuro", Amount: 20000, Kind: model.KindEsperado, Status: model.StatusEsperado,
	})
	if err != nil {
		t.Fatalf("CreateExpense: %v", err)
	}

	debt, err := GetDebt(conn, debtID)
	if err != nil {
		t.Fatalf("GetDebt: %v", err)
	}
	if debt.Balance != 500000 {
		t.Fatalf("balance before registering = %d, want unchanged %d", debt.Balance, 500000)
	}

	if err := RegisterExpense(conn, expenseID); err != nil {
		t.Fatalf("RegisterExpense: %v", err)
	}

	expense, err := GetExpense(conn, expenseID)
	if err != nil {
		t.Fatalf("GetExpense: %v", err)
	}
	if expense.Status != model.StatusRegistrado {
		t.Fatalf("status after register = %q, want %q", expense.Status, model.StatusRegistrado)
	}

	debt, err = GetDebt(conn, debtID)
	if err != nil {
		t.Fatalf("GetDebt after register: %v", err)
	}
	if debt.Balance != 480000 {
		t.Fatalf("balance after register = %d, want %d", debt.Balance, 480000)
	}
}

func TestUpsertAllocationOverwritesNotDuplicates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cartera.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	categories, err := ListCategories(conn)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	catID := categories[0].ID

	if err := UpsertAllocation(conn, model.Allocation{Month: "2026-07", CategoryID: catID, PlannedAmount: 100000}); err != nil {
		t.Fatalf("first UpsertAllocation: %v", err)
	}
	if err := UpsertAllocation(conn, model.Allocation{Month: "2026-07", CategoryID: catID, PlannedAmount: 250000}); err != nil {
		t.Fatalf("second UpsertAllocation: %v", err)
	}

	allocations, err := ListAllocations(conn, "2026-07")
	if err != nil {
		t.Fatalf("ListAllocations: %v", err)
	}
	if len(allocations) != 1 {
		t.Fatalf("allocation count = %d, want 1 (upsert should not duplicate)", len(allocations))
	}
	if allocations[0].PlannedAmount != 250000 {
		t.Fatalf("planned amount = %d, want overwritten value %d", allocations[0].PlannedAmount, 250000)
	}
}

func TestCopyAllocationsOnlyFillsAbsentCategories(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cartera.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()

	categories, err := ListCategories(conn)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if len(categories) < 2 {
		t.Fatal("need at least 2 seeded categories for this test")
	}
	catA, catB := categories[0].ID, categories[1].ID

	if err := UpsertAllocation(conn, model.Allocation{Month: "2026-06", CategoryID: catA, PlannedAmount: 500000}); err != nil {
		t.Fatalf("seed prev month catA: %v", err)
	}
	if err := UpsertAllocation(conn, model.Allocation{Month: "2026-06", CategoryID: catB, PlannedAmount: 300000}); err != nil {
		t.Fatalf("seed prev month catB: %v", err)
	}
	// Target month already has an explicit (different) value for catB.
	if err := UpsertAllocation(conn, model.Allocation{Month: "2026-07", CategoryID: catB, PlannedAmount: 999999}); err != nil {
		t.Fatalf("seed target month catB: %v", err)
	}

	if err := CopyAllocations(conn, "2026-06", "2026-07"); err != nil {
		t.Fatalf("CopyAllocations: %v", err)
	}

	allocations, err := ListAllocations(conn, "2026-07")
	if err != nil {
		t.Fatalf("ListAllocations: %v", err)
	}
	byCategory := make(map[int64]int64, len(allocations))
	for _, a := range allocations {
		byCategory[a.CategoryID] = a.PlannedAmount
	}

	if byCategory[catA] != 500000 {
		t.Fatalf("catA copied value = %d, want %d (was absent, should be filled)", byCategory[catA], 500000)
	}
	if byCategory[catB] != 999999 {
		t.Fatalf("catB value = %d, want unchanged %d (already present, must not be overwritten)", byCategory[catB], 999999)
	}
}

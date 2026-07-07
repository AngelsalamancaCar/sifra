package budget

import (
	"testing"

	"cartera/internal/model"
)

func TestComputeKnownAnswerScenario(t *testing.T) {
	const (
		vivienda   = 1
		otros      = 8
		pagoDeudas = 11
		month      = "2026-07"
	)

	categories := []model.Category{
		{ID: vivienda, Bucket: model.BucketEsencial},
		{ID: otros, Bucket: model.BucketDiscrecional},
		{ID: pagoDeudas, Bucket: model.BucketDeuda},
	}

	allocations := []model.Allocation{
		{Month: month, CategoryID: vivienda, PlannedAmount: 800000}, // $8,000 rent envelope
		{Month: month, CategoryID: otros, PlannedAmount: 50000},     // $500 envelope
	}

	expenses := []model.Expense{
		{CategoryID: vivienda, Month: month, Amount: 800000, Kind: model.KindProgramado, Status: model.StatusRegistrado}, // rent, paid
		{CategoryID: otros, Month: month, Amount: 30000, Kind: model.KindNoProgramado, Status: model.StatusRegistrado},   // real spend
		{CategoryID: otros, Month: month, Amount: 30000, Kind: model.KindEsperado, Status: model.StatusEsperado},         // expected, not yet spent
	}

	incomeSources := []model.IncomeSource{
		{Amount: 3000000, Recurrence: model.RecurrenceMensual, Active: true}, // $30,000/mo
	}

	debtID := int64(1)
	debts := []model.Debt{
		{ID: debtID, MinPayment: 50000, Active: true}, // $500 min payment, unpaid this month
	}

	result := Compute(month, categories, allocations, expenses, incomeSources, debts)

	s := result.Summary
	if s.IngresoTotal != 3000000 {
		t.Errorf("IngresoTotal = %d, want %d", s.IngresoTotal, 3000000)
	}
	// Comprometido = max(800000,800000) [vivienda] + max(50000,60000) [otros] + max(0,0) [deudas] = 860000
	if s.Comprometido != 860000 {
		t.Errorf("Comprometido = %d, want %d", s.Comprometido, 860000)
	}
	// Gastado = registrado only = 800000 + 30000
	if s.Gastado != 830000 {
		t.Errorf("Gastado = %d, want %d", s.Gastado, 830000)
	}
	// Libre = 3000000 - 860000
	if s.Libre != 2140000 {
		t.Errorf("Libre = %d, want %d", s.Libre, 2140000)
	}
	// CargaDeuda = 0 (no deuda-bucket expenses) + 50000 (unpaid min payment)
	if s.CargaDeuda != 50000 {
		t.Errorf("CargaDeuda = %d, want %d", s.CargaDeuda, 50000)
	}
	wantPct := 50000.0 / 3000000.0 * 100
	if diff := s.CargaDeudaPercent - wantPct; diff > 0.0001 || diff < -0.0001 {
		t.Errorf("CargaDeudaPercent = %v, want %v", s.CargaDeudaPercent, wantPct)
	}

	rowByCategory := make(map[int64]CategoryRow, len(result.Categories))
	for _, row := range result.Categories {
		rowByCategory[row.CategoryID] = row
	}

	viviendaRow := rowByCategory[vivienda]
	if viviendaRow.Planned != 800000 || viviendaRow.Gastado != 800000 || viviendaRow.Restante != 0 || viviendaRow.OverBudget {
		t.Errorf("vivienda row = %+v, want planned=800000 gastado=800000 restante=0 overBudget=false", viviendaRow)
	}

	otrosRow := rowByCategory[otros]
	if otrosRow.Planned != 50000 || otrosRow.Gastado != 30000 || otrosRow.Restante != 20000 || otrosRow.OverBudget {
		t.Errorf("otros row = %+v, want planned=50000 gastado=30000 restante=20000 overBudget=false", otrosRow)
	}

	deudasRow := rowByCategory[pagoDeudas]
	if deudasRow.Planned != 0 || deudasRow.Gastado != 0 || deudasRow.Restante != 0 || deudasRow.OverBudget {
		t.Errorf("deudas row = %+v, want all zero, overBudget=false", deudasRow)
	}

	bucketByName := make(map[string]BucketRow, len(result.Buckets))
	for _, b := range result.Buckets {
		bucketByName[b.Bucket] = b
	}
	if diff := bucketByName[model.BucketEsencial].ActualPercent - (800000.0 / 3000000.0 * 100); diff > 0.0001 || diff < -0.0001 {
		t.Errorf("esencial bucket pct = %v, want %v", bucketByName[model.BucketEsencial].ActualPercent, 800000.0/3000000.0*100)
	}
	if diff := bucketByName[model.BucketDiscrecional].ActualPercent - (30000.0 / 3000000.0 * 100); diff > 0.0001 || diff < -0.0001 {
		t.Errorf("discrecional bucket pct = %v, want %v", bucketByName[model.BucketDiscrecional].ActualPercent, 30000.0/3000000.0*100)
	}
	if bucketByName["ahorro_deuda"].ActualPercent != 0 {
		t.Errorf("ahorro_deuda bucket pct = %v, want 0", bucketByName["ahorro_deuda"].ActualPercent)
	}
}

func TestComputeCategoryOverBudget(t *testing.T) {
	const catID = 1
	categories := []model.Category{{ID: catID, Bucket: model.BucketDiscrecional}}
	allocations := []model.Allocation{{Month: "2026-07", CategoryID: catID, PlannedAmount: 10000}}
	expenses := []model.Expense{
		{CategoryID: catID, Month: "2026-07", Amount: 15000, Status: model.StatusRegistrado},
	}

	result := Compute("2026-07", categories, allocations, expenses, nil, nil)

	if len(result.Categories) != 1 {
		t.Fatalf("got %d category rows, want 1", len(result.Categories))
	}
	row := result.Categories[0]
	if row.Restante != -5000 {
		t.Errorf("Restante = %d, want %d", row.Restante, -5000)
	}
	if !row.OverBudget {
		t.Error("OverBudget = false, want true")
	}
}

func TestComputeDebtCountsAsPaidWhenRegisteredExpenseExists(t *testing.T) {
	debtID := int64(1)
	categories := []model.Category{{ID: 1, Bucket: model.BucketDeuda}}
	expenses := []model.Expense{
		{CategoryID: 1, Month: "2026-07", Amount: 50000, Status: model.StatusRegistrado, DebtID: &debtID},
	}
	debts := []model.Debt{{ID: debtID, MinPayment: 50000, Active: true}}

	result := Compute("2026-07", categories, nil, expenses, nil, debts)

	// The 50000 payment already appears in the deuda-bucket sum; since a
	// registrado expense references debt 1, its min_payment is NOT added again.
	if result.Summary.CargaDeuda != 50000 {
		t.Errorf("CargaDeuda = %d, want %d (min payment should not double-count a paid debt)", result.Summary.CargaDeuda, 50000)
	}
}

func TestTotalIncomeMensualAndUnico(t *testing.T) {
	sources := []model.IncomeSource{
		{Amount: 3000000, Recurrence: model.RecurrenceMensual, Active: true},
		{Amount: 500000, Recurrence: model.RecurrenceMensual, Active: false}, // inactive, excluded
		{Amount: 100000, Recurrence: model.RecurrenceUnico, Month: "2026-07", Active: true},
		{Amount: 200000, Recurrence: model.RecurrenceUnico, Month: "2026-08", Active: true}, // different month, excluded
	}
	got := TotalIncome(sources, "2026-07")
	if got != 3100000 {
		t.Errorf("TotalIncome = %d, want %d", got, 3100000)
	}
}

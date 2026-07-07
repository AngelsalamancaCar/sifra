// Package budget computes the monthly dashboard snapshot from already-loaded
// rows. Functions here are pure (no DB access) so they can be unit tested
// with known-answer fixtures.
package budget

import "cartera/internal/model"

// CategoryRow is one row of the per-category planeado/gastado/restante table.
type CategoryRow struct {
	CategoryID int64
	Bucket     string
	Planned    int64 // centavos
	Gastado    int64 // centavos; status='registrado' expenses only
	Restante   int64 // centavos; Planned - Gastado, can be negative
	OverBudget bool
}

// BucketRow is one row of the bucket bar vs the 50/30/20 reference line.
type BucketRow struct {
	Bucket        string // "esencial" | "discrecional" | "ahorro_deuda"
	ActualPercent float64
	TargetPercent float64
}

// Result is the full computed dashboard snapshot for a month.
type Result struct {
	Summary    model.MonthSummary
	Categories []CategoryRow
	Buckets    []BucketRow
}

// TotalIncome sums active mensual income sources plus any unico income dated
// to month.
func TotalIncome(sources []model.IncomeSource, month string) int64 {
	var total int64
	for _, s := range sources {
		if !s.Active {
			continue
		}
		if s.Recurrence == model.RecurrenceMensual {
			total += s.Amount
			continue
		}
		if s.Recurrence == model.RecurrenceUnico && s.Month == month {
			total += s.Amount
		}
	}
	return total
}

// Compute builds the dashboard Result for month from already-month-scoped
// expenses/allocations (both parameters must already be filtered to month)
// and the full category/income/debt lists.
func Compute(month string, categories []model.Category, allocations []model.Allocation, expenses []model.Expense, incomeSources []model.IncomeSource, debts []model.Debt) Result {
	categoryBucket := make(map[int64]string, len(categories))
	for _, c := range categories {
		categoryBucket[c.ID] = c.Bucket
	}

	planned := make(map[int64]int64, len(allocations))
	for _, a := range allocations {
		planned[a.CategoryID] = a.PlannedAmount
	}

	actualAll := make(map[int64]int64, len(categories))        // any kind/status
	actualRegistrado := make(map[int64]int64, len(categories)) // status='registrado' only

	var gastadoTotal int64
	var deudaBucketSum int64
	paidDebtIDs := make(map[int64]bool)

	for _, e := range expenses {
		actualAll[e.CategoryID] += e.Amount
		if e.Status == model.StatusRegistrado {
			actualRegistrado[e.CategoryID] += e.Amount
			gastadoTotal += e.Amount
			if e.DebtID != nil {
				paidDebtIDs[*e.DebtID] = true
			}
		}
		if categoryBucket[e.CategoryID] == model.BucketDeuda {
			deudaBucketSum += e.Amount
		}
	}

	var comprometido int64
	for _, c := range categories {
		comprometido += max64(planned[c.ID], actualAll[c.ID])
	}

	ingresoTotal := TotalIncome(incomeSources, month)
	libre := ingresoTotal - comprometido

	cargaDeuda := deudaBucketSum
	for _, d := range debts {
		if d.Active && !paidDebtIDs[d.ID] {
			cargaDeuda += d.MinPayment
		}
	}
	var cargaDeudaPercent float64
	if ingresoTotal > 0 {
		cargaDeudaPercent = float64(cargaDeuda) / float64(ingresoTotal) * 100
	}

	rows := make([]CategoryRow, 0, len(categories))
	for _, c := range categories {
		p := planned[c.ID]
		g := actualRegistrado[c.ID]
		restante := p - g
		rows = append(rows, CategoryRow{
			CategoryID: c.ID,
			Bucket:     c.Bucket,
			Planned:    p,
			Gastado:    g,
			Restante:   restante,
			OverBudget: restante < 0,
		})
	}

	bucketActual := make(map[string]int64, 4)
	for _, c := range categories {
		bucketActual[c.Bucket] += actualRegistrado[c.ID]
	}
	buckets := []BucketRow{
		{Bucket: model.BucketEsencial, ActualPercent: pct(bucketActual[model.BucketEsencial], ingresoTotal), TargetPercent: 50},
		{Bucket: model.BucketDiscrecional, ActualPercent: pct(bucketActual[model.BucketDiscrecional], ingresoTotal), TargetPercent: 30},
		{Bucket: "ahorro_deuda", ActualPercent: pct(bucketActual[model.BucketAhorro]+bucketActual[model.BucketDeuda], ingresoTotal), TargetPercent: 20},
	}

	return Result{
		Summary: model.MonthSummary{
			Month:             month,
			IngresoTotal:      ingresoTotal,
			Comprometido:      comprometido,
			Gastado:           gastadoTotal,
			Libre:             libre,
			CargaDeuda:        cargaDeuda,
			CargaDeudaPercent: cargaDeudaPercent,
		},
		Categories: rows,
		Buckets:    buckets,
	}
}

func pct(amount, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(amount) / float64(total) * 100
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

package server

import (
	"net/http"

	"cartera/internal/budget"
	"cartera/internal/db"
	"cartera/internal/model"
	"cartera/internal/prompts"
)

// trendData is the shared, already-computed financial history used by both
// /analisis (prompt packages) and /estabilidad (rule engine + 4th package).
type trendData struct {
	Categories              []model.Category
	Debts                   []model.Debt
	Results                 []budget.Result // one per month in the range, ascending
	EmergencyFundCumulative int64
	ExpectedUpcoming        []model.Expense // status=esperado, month >= currentMonth()
}

// loadTrendData computes a budget.Result for every month in [fromMonth, toMonth].
func (s *Server) loadTrendData(fromMonth, toMonth string) (trendData, error) {
	categories, err := db.ListCategories(s.db)
	if err != nil {
		return trendData{}, err
	}
	debts, err := db.ListDebts(s.db)
	if err != nil {
		return trendData{}, err
	}
	incomeSources, err := db.ListIncomeSources(s.db)
	if err != nil {
		return trendData{}, err
	}

	var results []budget.Result
	for _, m := range monthsBetween(fromMonth, toMonth) {
		if err := db.MaterializeMonth(s.db, m); err != nil {
			return trendData{}, err
		}
		allocations, err := db.ListAllocations(s.db, m)
		if err != nil {
			return trendData{}, err
		}
		expenses, err := db.ListAllExpensesByMonth(s.db, m)
		if err != nil {
			return trendData{}, err
		}
		results = append(results, budget.Compute(m, categories, allocations, expenses, incomeSources, debts))
	}

	var emergencyFundID int64
	for _, c := range categories {
		if c.NameES == "Fondo de emergencia" {
			emergencyFundID = c.ID
			break
		}
	}
	var emergencyFundCumulative int64
	if emergencyFundID != 0 {
		emergencyFundCumulative, err = db.SumRegisteredExpensesByCategory(s.db, emergencyFundID)
		if err != nil {
			return trendData{}, err
		}
	}

	expectedUpcoming, err := db.ListExpectedExpenses(s.db, currentMonth())
	if err != nil {
		return trendData{}, err
	}

	return trendData{
		Categories:              categories,
		Debts:                   debts,
		Results:                 results,
		EmergencyFundCumulative: emergencyFundCumulative,
		ExpectedUpcoming:        expectedUpcoming,
	}, nil
}

// bucketActual sums the registrado-only actual (Gastado) across every
// category in bucket for one month's result.
func bucketActual(r budget.Result, bucket string) int64 {
	var total int64
	for _, row := range r.Categories {
		if row.Bucket == bucket {
			total += row.Gastado
		}
	}
	return total
}

func defaultTrendRange() (string, string) {
	to := currentMonth()
	from := shiftMonth(to, -2)
	return from, to
}

// toPromptsData converts already-computed trend data into a prompts.Data
// snapshot in lang, ready for the 4 markdown builders.
func toPromptsData(td trendData, lang string) prompts.Data {
	months := make([]prompts.MonthFigures, len(td.Results))
	var sumAhorro, sumIncome, sumEsencial int64
	for i, r := range td.Results {
		categories := make([]prompts.CategoryFigure, 0, len(r.Categories))
		for _, row := range r.Categories {
			categories = append(categories, prompts.CategoryFigure{
				Name:    categoryNameFor(td.Categories, row.CategoryID, lang),
				Planned: row.Planned,
				Actual:  row.Gastado,
			})
		}
		months[i] = prompts.MonthFigures{
			Month:        r.Summary.Month,
			IngresoTotal: r.Summary.IngresoTotal,
			Libre:        r.Summary.Libre,
			Categories:   categories,
		}
		sumAhorro += bucketActual(r, model.BucketAhorro)
		sumIncome += r.Summary.IngresoTotal
		sumEsencial += bucketActual(r, model.BucketEsencial)
	}

	var activeDebts []prompts.DebtFigure
	for _, d := range td.Debts {
		if d.Active {
			activeDebts = append(activeDebts, prompts.DebtFigure{Name: d.Name, Balance: d.Balance, APR: d.APR, MinPayment: d.MinPayment})
		}
	}

	var expected []prompts.ExpectedFigure
	for _, e := range td.ExpectedUpcoming {
		expected = append(expected, prompts.ExpectedFigure{Month: e.Month, Description: e.Description, Amount: e.Amount})
	}

	var savingsRate, debtToIncome, emergencyFundMonths float64
	if sumIncome > 0 {
		savingsRate = float64(sumAhorro) / float64(sumIncome) * 100
	}
	if len(td.Results) > 0 {
		debtToIncome = td.Results[len(td.Results)-1].Summary.CargaDeudaPercent
	}
	avgEsencial := int64(0)
	if len(td.Results) > 0 {
		avgEsencial = sumEsencial / int64(len(td.Results))
	}
	if avgEsencial > 0 {
		emergencyFundMonths = float64(td.EmergencyFundCumulative) / float64(avgEsencial)
	}

	return prompts.Data{
		Lang:                lang,
		Months:              months,
		Debts:               activeDebts,
		ExpectedUpcoming:    expected,
		SavingsRatePercent:  savingsRate,
		DebtToIncomePercent: debtToIncome,
		EmergencyFundMonths: emergencyFundMonths,
	}
}

type analisisPageData struct {
	pageData
	FromMonth     string
	ToMonth       string
	AlivioDeuda   string
	PlanMensual   string
	AreasProblema string
	Estabilidad   string
}

func (s *Server) handleAnalisis(w http.ResponseWriter, r *http.Request) {
	defaultFrom, defaultTo := defaultTrendRange()
	from := r.URL.Query().Get("desde")
	to := r.URL.Query().Get("hasta")
	if !isValidMonth(from) || !isValidMonth(to) || from > to {
		from, to = defaultFrom, defaultTo
	}

	td, err := s.loadTrendData(from, to)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	lang := s.currentLang()
	pd := toPromptsData(td, lang)

	data := analisisPageData{
		pageData:      s.basePageData("analisis", "nav.analisis"),
		FromMonth:     from,
		ToMonth:       to,
		AlivioDeuda:   prompts.AlivioDeuda(pd),
		PlanMensual:   prompts.PlanMensual(pd),
		AreasProblema: prompts.AreasProblema(pd),
		Estabilidad:   prompts.EstabilidadLargoPlazo(pd),
	}
	if err := s.templates["analisis.html"].ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

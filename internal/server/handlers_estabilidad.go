package server

import (
	"net/http"

	"cartera/internal/advice"
	"cartera/internal/i18n"
	"cartera/internal/model"
	"cartera/internal/prompts"
)

type suggestionView struct {
	Severity string
	Message  string
	Why      string
}

type estabilidadPageData struct {
	pageData
	Suggestions []suggestionView
	Paquete     string
}

func (s *Server) handleEstabilidad(w http.ResponseWriter, r *http.Request) {
	from, to := defaultTrendRange()
	td, err := s.loadTrendData(from, to)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	lang := s.currentLang()
	adviceInput := toAdviceInput(td)
	suggestions := advice.Evaluate(adviceInput)

	views := make([]suggestionView, len(suggestions))
	for i, sug := range suggestions {
		msg := ""
		if sug.Key != "" {
			if sug.Detail != "" {
				msg = i18n.T(lang, sug.Key, sug.Detail)
			} else {
				msg = i18n.T(lang, sug.Key)
			}
		}
		why := ""
		if sug.WhyKey != "" {
			why = i18n.T(lang, sug.WhyKey)
		}
		views[i] = suggestionView{Severity: sug.Severity, Message: msg, Why: why}
	}

	pd := toPromptsData(td, lang)
	data := estabilidadPageData{
		pageData:    s.basePageData("estabilidad", "nav.estabilidad"),
		Suggestions: views,
		Paquete:     prompts.EstabilidadLargoPlazo(pd),
	}
	if err := s.templates["estabilidad.html"].ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func toAdviceInput(td trendData) advice.Input {
	months := make([]advice.MonthSnapshot, len(td.Results))
	for i, r := range td.Results {
		categories := make([]advice.CategoryMonth, 0, len(r.Categories))
		for _, row := range r.Categories {
			categories = append(categories, advice.CategoryMonth{CategoryID: row.CategoryID, Planned: row.Planned, Actual: row.Gastado})
		}
		months[i] = advice.MonthSnapshot{
			Month:             r.Summary.Month,
			IngresoTotal:      r.Summary.IngresoTotal,
			Libre:             r.Summary.Libre,
			CargaDeudaPercent: r.Summary.CargaDeudaPercent,
			EsencialActual:    bucketActual(r, model.BucketEsencial),
			AhorroActual:      bucketActual(r, model.BucketAhorro),
			Categories:        categories,
		}
	}

	nextMonth := shiftMonth(currentMonth(), 1)
	var nextMonthExpected int64
	for _, e := range td.ExpectedUpcoming {
		if e.Month == nextMonth {
			nextMonthExpected += e.Amount
		}
	}

	return advice.Input{
		Months:                  months,
		Debts:                   td.Debts,
		EmergencyFundCumulative: td.EmergencyFundCumulative,
		NextMonthExpected:       nextMonthExpected,
	}
}

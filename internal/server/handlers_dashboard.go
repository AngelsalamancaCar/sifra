package server

import (
	"fmt"
	"net/http"

	"cartera/internal/budget"
	"cartera/internal/db"
	"cartera/internal/model"
)

type categoryRowView struct {
	CategoryName    string
	PlannedDisplay  string
	GastadoDisplay  string
	RestanteDisplay string
	OverBudget      bool
}

type bucketBarView struct {
	LabelKey             string
	ActualPercentDisplay string
	TargetPercentDisplay string
	BarWidth             float64 // 0-200, SVG px (viewBox is 200 wide = 100%)
	TickX                float64 // 0-200
	OverTarget           bool
}

type dashboardPageData struct {
	pageData
	Month     string
	PrevMonth string
	NextMonth string

	IngresoTotalDisplay      string
	ComprometidoDisplay      string
	GastadoDisplay           string
	LibreDisplay             string
	LibreValue               int64
	CargaDeudaDisplay        string
	CargaDeudaPercentDisplay string

	Buckets    []bucketBarView
	Categories []categoryRowView
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	month := monthParam(r)
	if err := db.MaterializeMonth(s.db, month); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	categories, err := db.ListCategories(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	allocations, err := db.ListAllocations(s.db, month)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	expenses, err := db.ListAllExpensesByMonth(s.db, month)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	incomeSources, err := db.ListIncomeSources(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	debts, err := db.ListDebts(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	result := budget.Compute(month, categories, allocations, expenses, incomeSources, debts)
	lang := s.currentLang()

	categoryRows := make([]categoryRowView, 0, len(result.Categories))
	for _, row := range result.Categories {
		var archived bool
		for _, c := range categories {
			if c.ID == row.CategoryID {
				archived = c.Archived
				break
			}
		}
		if archived {
			continue
		}
		categoryRows = append(categoryRows, categoryRowView{
			CategoryName:    categoryNameFor(categories, row.CategoryID, lang),
			PlannedDisplay:  model.FormatMXN(row.Planned),
			GastadoDisplay:  model.FormatMXN(row.Gastado),
			RestanteDisplay: model.FormatMXN(row.Restante),
			OverBudget:      row.OverBudget,
		})
	}

	buckets := make([]bucketBarView, len(result.Buckets))
	for i, b := range result.Buckets {
		buckets[i] = bucketBarView{
			LabelKey:             "dashboard.bucket." + b.Bucket,
			ActualPercentDisplay: fmt.Sprintf("%.1f%%", b.ActualPercent),
			TargetPercentDisplay: fmt.Sprintf("%.1f%%", b.TargetPercent),
			BarWidth:             clampPercent(b.ActualPercent) * 2,
			TickX:                clampPercent(b.TargetPercent) * 2,
			OverTarget:           b.ActualPercent > b.TargetPercent,
		}
	}

	data := dashboardPageData{
		pageData:                 s.basePageData("panel", "nav.panel"),
		Month:                    month,
		PrevMonth:                shiftMonth(month, -1),
		NextMonth:                shiftMonth(month, 1),
		IngresoTotalDisplay:      model.FormatMXN(result.Summary.IngresoTotal),
		ComprometidoDisplay:      model.FormatMXN(result.Summary.Comprometido),
		GastadoDisplay:           model.FormatMXN(result.Summary.Gastado),
		LibreDisplay:             model.FormatMXN(result.Summary.Libre),
		LibreValue:               result.Summary.Libre,
		CargaDeudaDisplay:        model.FormatMXN(result.Summary.CargaDeuda),
		CargaDeudaPercentDisplay: fmt.Sprintf("%.1f%%", result.Summary.CargaDeudaPercent),
		Buckets:                  buckets,
		Categories:               categoryRows,
	}
	if err := s.templates["dashboard.html"].ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func clampPercent(p float64) float64 {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

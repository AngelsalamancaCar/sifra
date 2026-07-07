package server

import (
	"fmt"
	"net/http"
	"strings"

	"cartera/internal/budget"
	"cartera/internal/db"
	"cartera/internal/model"
)

type allocationView struct {
	CategoryID    int64
	CategoryName  string
	PlannedAmount int64
	AmountDisplay string
}

type presupuestoPageData struct {
	pageData
	Month     string
	PrevMonth string
	NextMonth string

	Allocations []allocationView

	IngresoTotalDisplay  string
	TotalAsignadoDisplay string
	LibreDisplay         string
	LibreValue           int64

	Errors []string
}

func (s *Server) handlePresupuestoList(w http.ResponseWriter, r *http.Request) {
	month := monthParam(r)
	s.renderPresupuesto(w, r, month, nil, nil)
}

// renderPresupuesto renders the envelope editor. rawOverride, when non-nil,
// redisplays exactly what the user typed for categories present in the map
// (used after a validation failure) instead of the saved planned amount.
func (s *Server) renderPresupuesto(w http.ResponseWriter, r *http.Request, month string, rawOverride map[int64]string, errs []string) {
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
	incomeSources, err := db.ListIncomeSources(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	allocMap := make(map[int64]int64, len(allocations))
	for _, a := range allocations {
		allocMap[a.CategoryID] = a.PlannedAmount
	}

	lang := s.currentLang()
	var totalAsignado int64
	var views []allocationView
	for _, c := range categories {
		if c.Archived {
			continue
		}
		planned := allocMap[c.ID]
		totalAsignado += planned

		display := model.FormatMXN(planned)
		if rawOverride != nil {
			if v, ok := rawOverride[c.ID]; ok {
				display = v
			}
		}

		name := c.NameES
		if lang == "en" {
			name = c.NameEN
		}
		views = append(views, allocationView{
			CategoryID:    c.ID,
			CategoryName:  name,
			PlannedAmount: planned,
			AmountDisplay: display,
		})
	}

	ingresoTotal := budget.TotalIncome(incomeSources, month)
	libre := ingresoTotal - totalAsignado

	data := presupuestoPageData{
		pageData:             s.basePageData("presupuesto", "nav.presupuesto"),
		Month:                month,
		PrevMonth:            shiftMonth(month, -1),
		NextMonth:            shiftMonth(month, 1),
		Allocations:          views,
		IngresoTotalDisplay:  model.FormatMXN(ingresoTotal),
		TotalAsignadoDisplay: model.FormatMXN(totalAsignado),
		LibreDisplay:         model.FormatMXN(libre),
		LibreValue:           libre,
		Errors:               errs,
	}
	if err := s.templates["presupuesto.html"].ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handlePresupuestoSave(w http.ResponseWriter, r *http.Request) {
	month := formMonth(r)

	categories, err := db.ListCategories(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	planned, raw, errs := parsePresupuestoForm(r, categories)
	if len(errs) > 0 {
		s.renderPresupuesto(w, r, month, raw, errs)
		return
	}

	for categoryID, amount := range planned {
		if err := db.UpsertAllocation(s.db, model.Allocation{Month: month, CategoryID: categoryID, PlannedAmount: amount}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	http.Redirect(w, r, "/presupuesto?mes="+month, http.StatusSeeOther)
}

// parsePresupuestoForm reads one "monto_<categoryID>" field per non-archived
// category. A blank field is treated as 0, not an error. On any invalid
// (non-blank, unparseable) amount it returns the raw strings for redisplay
// and a single generic error, matching the rest of the form-handling code's
// i18n-key error convention.
func parsePresupuestoForm(r *http.Request, categories []model.Category) (map[int64]int64, map[int64]string, []string) {
	planned := make(map[int64]int64)
	raw := make(map[int64]string)
	invalid := false

	for _, c := range categories {
		if c.Archived {
			continue
		}
		field := fmt.Sprintf("monto_%d", c.ID)
		v := strings.TrimSpace(r.FormValue(field))
		raw[c.ID] = v
		if v == "" {
			planned[c.ID] = 0
			continue
		}
		amount, err := model.ParseMXN(v)
		if err != nil {
			invalid = true
			continue
		}
		planned[c.ID] = amount
	}

	var errs []string
	if invalid {
		errs = append(errs, "errors.amount_invalid")
	}
	return planned, raw, errs
}

func (s *Server) handlePresupuestoCopiar(w http.ResponseWriter, r *http.Request) {
	month := formMonth(r)
	prevMonth := shiftMonth(month, -1)
	if err := db.CopyAllocations(s.db, prevMonth, month); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/presupuesto?mes="+month, http.StatusSeeOther)
}

package server

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"cartera/internal/db"
	"cartera/internal/model"
)

type incomeSourceView struct {
	model.IncomeSource
	AmountDisplay string
}

type ingresosPageData struct {
	pageData
	Sources []incomeSourceView
	Editing *incomeSourceView
	Errors  []string
}

func (s *Server) handleIngresosList(w http.ResponseWriter, r *http.Request) {
	s.renderIngresos(w, nil, nil)
}

func (s *Server) renderIngresos(w http.ResponseWriter, editing *incomeSourceView, errs []string) {
	sources, err := db.ListIncomeSources(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	views := make([]incomeSourceView, len(sources))
	for i, src := range sources {
		views[i] = incomeSourceView{IncomeSource: src, AmountDisplay: model.FormatMXN(src.Amount)}
	}

	data := ingresosPageData{
		pageData: s.basePageData("ingresos", "nav.ingresos"),
		Sources:  views,
		Editing:  editing,
		Errors:   errs,
	}
	if err := s.templates["ingresos.html"].ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleIngresosCreate(w http.ResponseWriter, r *http.Request) {
	src, amountRaw, errs := parseIncomeSourceForm(r)
	if len(errs) > 0 {
		s.renderIngresos(w, &incomeSourceView{IncomeSource: src, AmountDisplay: amountRaw}, errs)
		return
	}
	if _, err := db.CreateIncomeSource(s.db, src); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/ingresos", http.StatusSeeOther)
}

func (s *Server) handleIngresosEditForm(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	src, err := db.GetIncomeSource(s.db, id)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderIngresos(w, &incomeSourceView{IncomeSource: src, AmountDisplay: model.FormatMXN(src.Amount)}, nil)
}

func (s *Server) handleIngresosUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	src, amountRaw, errs := parseIncomeSourceForm(r)
	src.ID = id
	if len(errs) > 0 {
		s.renderIngresos(w, &incomeSourceView{IncomeSource: src, AmountDisplay: amountRaw}, errs)
		return
	}
	if err := db.UpdateIncomeSource(s.db, src); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/ingresos", http.StatusSeeOther)
}

func (s *Server) handleIngresosDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	if err := db.DeleteIncomeSource(s.db, id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/ingresos", http.StatusSeeOther)
}

// parseIncomeSourceForm validates POSTed income-source fields. On error it
// returns the raw amount string too, so the form can be redisplayed with
// exactly what the user typed rather than a reformatted/zeroed value.
func parseIncomeSourceForm(r *http.Request) (model.IncomeSource, string, []string) {
	var errs []string

	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		errs = append(errs, "errors.name_required")
	}

	amountRaw := r.FormValue("amount")
	amount, err := model.ParseMXN(amountRaw)
	if err != nil {
		errs = append(errs, "errors.amount_invalid")
	}

	recurrence := r.FormValue("recurrence")
	if recurrence != model.RecurrenceMensual && recurrence != model.RecurrenceUnico {
		errs = append(errs, "errors.recurrence_invalid")
	}

	month := strings.TrimSpace(r.FormValue("month"))
	if recurrence == model.RecurrenceUnico && month == "" {
		errs = append(errs, "errors.month_required")
	}
	if recurrence == model.RecurrenceMensual {
		month = ""
	}

	active := r.FormValue("active") == "1"

	src := model.IncomeSource{
		Name:       name,
		Amount:     amount,
		Recurrence: recurrence,
		Month:      month,
		Active:     active,
	}
	return src, amountRaw, errs
}

// parseIDPathValue extracts the {id} path parameter, writing a 400 response
// and returning ok=false if it isn't a valid integer.
func parseIDPathValue(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

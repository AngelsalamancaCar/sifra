package server

import (
	"database/sql"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"cartera/internal/db"
	"cartera/internal/model"
)

var dateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

type expenseView struct {
	model.Expense
	AmountDisplay string
	CategoryName  string
	DebtName      string
	DebtIDValue   int64  // 0 = none; used for form <select> comparison
	TipoValue     string // mirrors Status; used for the estado radio
}

type recurringView struct {
	model.RecurringExpense
	AmountDisplay string
	CategoryName  string
}

type gastosPageData struct {
	pageData
	Month     string
	PrevMonth string
	NextMonth string

	Categories []model.Category
	Debts      []model.Debt

	Expenses        []expenseView
	FilterCategoria string
	FilterTipo      string

	Expected []expenseView

	Recurring []recurringView

	EditingExpense *expenseView
	ExpenseErrors  []string

	EditingRecurring *recurringView
	RecurringErrors  []string
}

func (s *Server) handleGastosList(w http.ResponseWriter, r *http.Request) {
	month := monthParam(r)
	if err := db.MaterializeMonth(s.db, month); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderGastos(w, r, month, nil, nil, nil, nil)
}

func (s *Server) renderGastos(w http.ResponseWriter, r *http.Request, month string, editingExpense *expenseView, expenseErrs []string, editingRecurring *recurringView, recurringErrs []string) {
	lang := s.currentLang()

	categories, err := db.ListCategories(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	debts, err := db.ListDebts(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	filterCategoria := r.URL.Query().Get("categoria")
	filterTipo := r.URL.Query().Get("tipo")
	var filterCategoryID int64
	if filterCategoria != "" {
		filterCategoryID, _ = strconv.ParseInt(filterCategoria, 10, 64)
	}

	expenses, err := db.ListExpensesByMonth(s.db, month, filterCategoryID, filterTipo)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	expected, err := db.ListExpectedExpenses(s.db, month)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	recurring, err := db.ListRecurringExpenses(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	expenseViews := make([]expenseView, len(expenses))
	for i, e := range expenses {
		expenseViews[i] = buildExpenseView(e, categories, debts, lang)
	}
	expectedViews := make([]expenseView, len(expected))
	for i, e := range expected {
		expectedViews[i] = buildExpenseView(e, categories, debts, lang)
	}
	recurringViews := make([]recurringView, len(recurring))
	for i, re := range recurring {
		recurringViews[i] = recurringView{
			RecurringExpense: re,
			AmountDisplay:    model.FormatMXN(re.Amount),
			CategoryName:     categoryNameFor(categories, re.CategoryID, lang),
		}
	}

	activeCategories := make([]model.Category, 0, len(categories))
	for _, c := range categories {
		if !c.Archived {
			activeCategories = append(activeCategories, c)
		}
	}
	activeDebts := make([]model.Debt, 0, len(debts))
	for _, d := range debts {
		if d.Active {
			activeDebts = append(activeDebts, d)
		}
	}

	data := gastosPageData{
		pageData:         s.basePageData("gastos", "nav.gastos"),
		Month:            month,
		PrevMonth:        shiftMonth(month, -1),
		NextMonth:        shiftMonth(month, 1),
		Categories:       activeCategories,
		Debts:            activeDebts,
		Expenses:         expenseViews,
		FilterCategoria:  filterCategoria,
		FilterTipo:       filterTipo,
		Expected:         expectedViews,
		Recurring:        recurringViews,
		EditingExpense:   editingExpense,
		ExpenseErrors:    expenseErrs,
		EditingRecurring: editingRecurring,
		RecurringErrors:  recurringErrs,
	}
	if err := s.templates["gastos.html"].ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func buildExpenseView(e model.Expense, categories []model.Category, debts []model.Debt, lang string) expenseView {
	var debtIDValue int64
	debtName := ""
	if e.DebtID != nil {
		debtIDValue = *e.DebtID
		debtName = debtNameFor(debts, *e.DebtID)
	}
	return expenseView{
		Expense:       e,
		AmountDisplay: model.FormatMXN(e.Amount),
		CategoryName:  categoryNameFor(categories, e.CategoryID, lang),
		DebtName:      debtName,
		DebtIDValue:   debtIDValue,
		TipoValue:     e.Status,
	}
}

func categoryNameFor(categories []model.Category, id int64, lang string) string {
	for _, c := range categories {
		if c.ID == id {
			if lang == "en" {
				return c.NameEN
			}
			return c.NameES
		}
	}
	return ""
}

func debtNameFor(debts []model.Debt, id int64) string {
	for _, d := range debts {
		if d.ID == id {
			return d.Name
		}
	}
	return ""
}

func (s *Server) handleGastosCreate(w http.ResponseWriter, r *http.Request) {
	month := formMonth(r)
	e, raw, errs := parseExpenseForm(r)

	categories, err := db.ListCategories(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	errs = append(errs, validateDebtCategory(e, categories)...)

	if len(errs) > 0 {
		view := expenseViewFromForm(0, e, raw)
		s.renderGastos(w, r, month, &view, errs, nil, nil)
		return
	}
	if _, err := db.CreateExpense(s.db, e); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/gastos?mes="+month, http.StatusSeeOther)
}

func (s *Server) handleGastosEditForm(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	month := monthParam(r)

	e, err := db.GetExpense(s.db, id)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	categories, err := db.ListCategories(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	debts, err := db.ListDebts(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	view := buildExpenseView(e, categories, debts, s.currentLang())
	s.renderGastos(w, r, month, &view, nil, nil, nil)
}

func (s *Server) handleGastosUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	month := formMonth(r)

	e, raw, errs := parseExpenseForm(r)
	e.ID = id

	categories, err := db.ListCategories(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	errs = append(errs, validateDebtCategory(e, categories)...)

	if len(errs) > 0 {
		view := expenseViewFromForm(id, e, raw)
		s.renderGastos(w, r, month, &view, errs, nil, nil)
		return
	}
	if err := db.UpdateExpense(s.db, e); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/gastos?mes="+month, http.StatusSeeOther)
}

func (s *Server) handleGastosDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	month := formMonth(r)
	if err := db.DeleteExpense(s.db, id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/gastos?mes="+month, http.StatusSeeOther)
}

func (s *Server) handleGastosRegistrar(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	month := formMonth(r)
	if err := db.RegisterExpense(s.db, id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/gastos?mes="+month, http.StatusSeeOther)
}

type expenseFormRaw struct {
	date, categoria, monto, descripcion, deuda, estado string
}

// parseExpenseForm validates POSTed expense fields. On error it returns the
// raw strings too, so the form can be redisplayed with exactly what the user
// typed. "estado" (registrado|esperado) drives Status directly and, for new
// rows, the derived Kind; on edit the caller preserves the original Kind by
// simply not writing it back to the DB (see UpdateExpense).
func parseExpenseForm(r *http.Request) (model.Expense, expenseFormRaw, []string) {
	var errs []string

	estado := r.FormValue("estado")
	if estado != model.StatusRegistrado && estado != model.StatusEsperado {
		errs = append(errs, "errors.estado_invalid")
	}

	dateRaw := strings.TrimSpace(r.FormValue("date"))
	if !dateRE.MatchString(dateRaw) {
		errs = append(errs, "errors.date_invalid")
	}

	categoriaRaw := r.FormValue("categoria")
	categoryID, err := strconv.ParseInt(categoriaRaw, 10, 64)
	if err != nil || categoryID <= 0 {
		errs = append(errs, "errors.category_required")
	}

	montoRaw := r.FormValue("monto")
	amount, err := model.ParseMXN(montoRaw)
	if err != nil {
		errs = append(errs, "errors.amount_invalid")
	}

	descripcion := strings.TrimSpace(r.FormValue("descripcion"))
	if descripcion == "" {
		errs = append(errs, "errors.description_required")
	}

	var debtID *int64
	deudaRaw := r.FormValue("deuda")
	if deudaRaw != "" {
		d, err := strconv.ParseInt(deudaRaw, 10, 64)
		if err != nil {
			errs = append(errs, "errors.debt_invalid")
		} else {
			debtID = &d
		}
	}

	kind := model.KindNoProgramado
	if estado == model.StatusEsperado {
		kind = model.KindEsperado
	}

	month := ""
	if len(dateRaw) >= 7 {
		month = dateRaw[:7]
	}

	e := model.Expense{
		Date:        dateRaw,
		Month:       month,
		CategoryID:  categoryID,
		DebtID:      debtID,
		Description: descripcion,
		Amount:      amount,
		Kind:        kind,
		Status:      estado,
	}
	raw := expenseFormRaw{date: dateRaw, categoria: categoriaRaw, monto: montoRaw, descripcion: descripcion, deuda: deudaRaw, estado: estado}
	return e, raw, errs
}

// validateDebtCategory enforces that a debt link is only allowed on an
// expense whose category is in the "deuda" bucket.
func validateDebtCategory(e model.Expense, categories []model.Category) []string {
	if e.DebtID == nil {
		return nil
	}
	for _, c := range categories {
		if c.ID == e.CategoryID {
			if c.Bucket != model.BucketDeuda {
				return []string{"errors.debt_requires_deuda_category"}
			}
			return nil
		}
	}
	return []string{"errors.category_required"}
}

// expenseViewFromForm rebuilds a view from raw submitted values (not
// reformatted) so a validation failure redisplays exactly what was typed.
func expenseViewFromForm(id int64, e model.Expense, raw expenseFormRaw) expenseView {
	debtIDValue, _ := strconv.ParseInt(raw.deuda, 10, 64)
	ex := e
	ex.ID = id
	return expenseView{
		Expense:       ex,
		AmountDisplay: raw.monto,
		DebtIDValue:   debtIDValue,
		TipoValue:     raw.estado,
	}
}

func (s *Server) handleRecurrentesCreate(w http.ResponseWriter, r *http.Request) {
	month := formMonth(r)
	re, raw, errs := parseRecurringForm(r)
	if len(errs) > 0 {
		view := recurringViewFromForm(0, re, raw)
		s.renderGastos(w, r, month, nil, nil, &view, errs)
		return
	}
	if _, err := db.CreateRecurringExpense(s.db, re); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/gastos?mes="+month, http.StatusSeeOther)
}

func (s *Server) handleRecurrentesEditForm(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	month := monthParam(r)

	re, err := db.GetRecurringExpense(s.db, id)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	categories, err := db.ListCategories(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	view := recurringView{
		RecurringExpense: re,
		AmountDisplay:    model.FormatMXN(re.Amount),
		CategoryName:     categoryNameFor(categories, re.CategoryID, s.currentLang()),
	}
	s.renderGastos(w, r, month, nil, nil, &view, nil)
}

func (s *Server) handleRecurrentesUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	month := formMonth(r)

	re, raw, errs := parseRecurringForm(r)
	re.ID = id
	if len(errs) > 0 {
		view := recurringViewFromForm(id, re, raw)
		s.renderGastos(w, r, month, nil, nil, &view, errs)
		return
	}
	if err := db.UpdateRecurringExpense(s.db, re); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/gastos?mes="+month, http.StatusSeeOther)
}

func (s *Server) handleRecurrentesDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	month := formMonth(r)
	if err := db.DeleteRecurringExpense(s.db, id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/gastos?mes="+month, http.StatusSeeOther)
}

type recurringFormRaw struct {
	monto string
}

func parseRecurringForm(r *http.Request) (model.RecurringExpense, recurringFormRaw, []string) {
	var errs []string

	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		errs = append(errs, "errors.name_required")
	}

	categoriaRaw := r.FormValue("categoria")
	categoryID, err := strconv.ParseInt(categoriaRaw, 10, 64)
	if err != nil || categoryID <= 0 {
		errs = append(errs, "errors.category_required")
	}

	montoRaw := r.FormValue("monto")
	amount, err := model.ParseMXN(montoRaw)
	if err != nil {
		errs = append(errs, "errors.amount_invalid")
	}

	diaRaw := strings.TrimSpace(r.FormValue("dia"))
	dia, err := strconv.Atoi(diaRaw)
	if err != nil || dia < 1 || dia > 28 {
		errs = append(errs, "errors.day_invalid")
	}

	active := r.FormValue("active") == "1"

	re := model.RecurringExpense{Name: name, CategoryID: categoryID, Amount: amount, DayOfMonth: dia, Active: active}
	raw := recurringFormRaw{monto: montoRaw}
	return re, raw, errs
}

func recurringViewFromForm(id int64, re model.RecurringExpense, raw recurringFormRaw) recurringView {
	re.ID = id
	return recurringView{RecurringExpense: re, AmountDisplay: raw.monto}
}

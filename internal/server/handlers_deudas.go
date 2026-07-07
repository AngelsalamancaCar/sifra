package server

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"cartera/internal/db"
	"cartera/internal/debt"
	"cartera/internal/model"
)

type debtView struct {
	model.Debt
	BalanceDisplay    string
	MinPaymentDisplay string
	APRDisplay        string
}

type payoffView struct {
	Order                []string
	Converges            bool
	MonthsDisplay        string
	TotalInterestDisplay string
}

type deudasPageData struct {
	pageData
	Debts                  []debtView
	Editing                *debtView
	Errors                 []string
	TotalBalanceDisplay    string
	TotalMinPaymentDisplay string
	AvgAPRDisplay          string

	ExtraDisplay    string
	SimulatorErrors []string
	Snowball        *payoffView
	Avalanche       *payoffView
}

func (s *Server) handleDeudasList(w http.ResponseWriter, r *http.Request) {
	s.renderDeudas(w, r, nil, nil)
}

func (s *Server) renderDeudas(w http.ResponseWriter, r *http.Request, editing *debtView, errs []string) {
	debts, err := db.ListDebts(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	views := make([]debtView, len(debts))
	var totalBalance, totalMinPayment int64
	var weightedAPRSum float64
	var activeDebts []debt.Debt
	for i, d := range debts {
		views[i] = debtView{
			Debt:              d,
			BalanceDisplay:    model.FormatMXN(d.Balance),
			MinPaymentDisplay: model.FormatMXN(d.MinPayment),
			APRDisplay:        fmt.Sprintf("%.2f%%", d.APR),
		}
		if d.Active {
			totalBalance += d.Balance
			totalMinPayment += d.MinPayment
			weightedAPRSum += float64(d.Balance) * d.APR
			activeDebts = append(activeDebts, debt.Debt{ID: d.ID, Name: d.Name, Balance: d.Balance, APR: d.APR, MinPayment: d.MinPayment})
		}
	}

	avgAPR := 0.0
	if totalBalance > 0 {
		avgAPR = weightedAPRSum / float64(totalBalance)
	}

	extraRaw := r.URL.Query().Get("extra")
	var extra int64
	var simErrs []string
	if extraRaw != "" {
		var err error
		extra, err = model.ParseMXN(extraRaw)
		if err != nil {
			simErrs = append(simErrs, "errors.amount_invalid")
			extra = 0
		}
	}

	var snowballView, avalancheView *payoffView
	if len(activeDebts) > 0 {
		snowballView = buildPayoffView(debt.Simulate(activeDebts, extra, debt.StrategySnowball))
		avalancheView = buildPayoffView(debt.Simulate(activeDebts, extra, debt.StrategyAvalanche))
	}

	data := deudasPageData{
		pageData:               s.basePageData("deudas", "nav.deudas"),
		Debts:                  views,
		Editing:                editing,
		Errors:                 errs,
		TotalBalanceDisplay:    model.FormatMXN(totalBalance),
		TotalMinPaymentDisplay: model.FormatMXN(totalMinPayment),
		AvgAPRDisplay:          fmt.Sprintf("%.2f%%", avgAPR),
		ExtraDisplay:           extraRaw,
		SimulatorErrors:        simErrs,
		Snowball:               snowballView,
		Avalanche:              avalancheView,
	}
	if err := s.templates["deudas.html"].ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func buildPayoffView(result debt.Result) *payoffView {
	if !result.Converges {
		return &payoffView{Converges: false}
	}
	order := make([]string, len(result.Order))
	for i, entry := range result.Order {
		order[i] = entry.Name
	}
	return &payoffView{
		Order:                order,
		Converges:            true,
		MonthsDisplay:        fmt.Sprintf("%d", result.Months),
		TotalInterestDisplay: model.FormatMXN(result.TotalInterest),
	}
}

func (s *Server) handleDeudasCreate(w http.ResponseWriter, r *http.Request) {
	d, raw, errs := parseDebtForm(r)
	if len(errs) > 0 {
		s.renderDeudas(w, r, &debtView{Debt: d, BalanceDisplay: raw.balance, MinPaymentDisplay: raw.minPayment, APRDisplay: raw.apr}, errs)
		return
	}
	if _, err := db.CreateDebt(s.db, d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/deudas", http.StatusSeeOther)
}

func (s *Server) handleDeudasEditForm(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	d, err := db.GetDebt(s.db, id)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderDeudas(w, r, &debtView{
		Debt:              d,
		BalanceDisplay:    model.FormatMXN(d.Balance),
		MinPaymentDisplay: model.FormatMXN(d.MinPayment),
		APRDisplay:        fmt.Sprintf("%.2f", d.APR),
	}, nil)
}

func (s *Server) handleDeudasUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	d, raw, errs := parseDebtForm(r)
	d.ID = id
	if len(errs) > 0 {
		s.renderDeudas(w, r, &debtView{Debt: d, BalanceDisplay: raw.balance, MinPaymentDisplay: raw.minPayment, APRDisplay: raw.apr}, errs)
		return
	}
	if err := db.UpdateDebt(s.db, d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/deudas", http.StatusSeeOther)
}

func (s *Server) handleDeudasDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	if err := db.DeleteDebt(s.db, id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/deudas", http.StatusSeeOther)
}

type debtFormRaw struct {
	balance    string
	apr        string
	minPayment string
}

// parseDebtForm validates POSTed debt fields, returning the raw strings too
// so an invalid submission can be redisplayed with what the user typed.
func parseDebtForm(r *http.Request) (model.Debt, debtFormRaw, []string) {
	var errs []string

	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		errs = append(errs, "errors.name_required")
	}

	balanceRaw := r.FormValue("balance")
	balance, err := model.ParseMXN(balanceRaw)
	if err != nil {
		errs = append(errs, "errors.balance_invalid")
	}

	aprRaw := r.FormValue("apr")
	apr, err := strconv.ParseFloat(strings.TrimSpace(aprRaw), 64)
	if err != nil {
		errs = append(errs, "errors.apr_invalid")
	}

	minPaymentRaw := r.FormValue("min_payment")
	minPayment, err := model.ParseMXN(minPaymentRaw)
	if err != nil {
		errs = append(errs, "errors.min_payment_invalid")
	}

	notes := strings.TrimSpace(r.FormValue("notes"))
	active := r.FormValue("active") == "1"

	d := model.Debt{
		Name:       name,
		Balance:    balance,
		APR:        apr,
		MinPayment: minPayment,
		Notes:      notes,
		Active:     active,
	}
	raw := debtFormRaw{balance: balanceRaw, apr: aprRaw, minPayment: minPaymentRaw}
	return d, raw, errs
}

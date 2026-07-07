// Package model holds Cartera's domain structs and MXN money helpers.
package model

// Bucket values for categories.expenses classification.
const (
	BucketEsencial     = "esencial"
	BucketDiscrecional = "discrecional"
	BucketAhorro       = "ahorro"
	BucketDeuda        = "deuda"
)

// Recurrence values for income_sources.
const (
	RecurrenceMensual = "mensual"
	RecurrenceUnico   = "unico"
)

// Kind values for expenses.
const (
	KindProgramado   = "programado"
	KindNoProgramado = "no_programado"
	KindEsperado     = "esperado"
)

// Status values for expenses.
const (
	StatusEsperado   = "esperado"
	StatusRegistrado = "registrado"
)

// Category is a spending/savings/debt classification bucket.
type Category struct {
	ID        int64
	NameES    string
	NameEN    string
	Bucket    string
	SortOrder int
	Archived  bool
}

// IncomeSource is a recurring or one-time source of income.
type IncomeSource struct {
	ID         int64
	Name       string
	Amount     int64 // centavos
	Recurrence string
	Month      string // "YYYY-MM"; only meaningful when Recurrence == RecurrenceUnico
	Active     bool
}

// Debt is an outstanding balance tracked for payoff planning.
type Debt struct {
	ID         int64
	Name       string
	Balance    int64 // centavos
	APR        float64
	MinPayment int64 // centavos
	Notes      string
	Active     bool
}

// Allocation is the planned (envelope) amount for a category in a given month.
type Allocation struct {
	ID            int64
	Month         string // "YYYY-MM"
	CategoryID    int64
	PlannedAmount int64 // centavos
}

// RecurringExpense is the definition used to materialize monthly "programado" expenses.
type RecurringExpense struct {
	ID         int64
	Name       string
	CategoryID int64
	Amount     int64 // centavos
	DayOfMonth int
	Active     bool
}

// Expense is a single dated expense entry (registered or expected).
type Expense struct {
	ID          int64
	Date        string // "YYYY-MM-DD"
	Month       string // "YYYY-MM"
	CategoryID  int64
	DebtID      *int64
	Description string
	Amount      int64 // centavos
	Kind        string
	RecurringID *int64
	Status      string
}

// MonthSummary is the computed dashboard snapshot for a month (see internal/budget).
type MonthSummary struct {
	Month             string
	IngresoTotal      int64 // centavos
	Comprometido      int64 // centavos
	Gastado           int64 // centavos
	Libre             int64 // centavos
	CargaDeuda        int64 // centavos
	CargaDeudaPercent float64
}

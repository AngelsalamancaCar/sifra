package db

import (
	"database/sql"
	"fmt"
	"time"

	"cartera/internal/model"
)

// GetSetting returns the value for key, or "" if not set.
func GetSetting(conn *sql.DB, key string) (string, error) {
	var value string
	err := conn.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("db: get setting %q: %w", key, err)
	}
	return value, nil
}

// SetSetting upserts a key/value pair in settings.
func SetSetting(conn *sql.DB, key, value string) error {
	_, err := conn.Exec(
		`INSERT INTO settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	if err != nil {
		return fmt.Errorf("db: set setting %q: %w", key, err)
	}
	return nil
}

// ListCategories returns all categories ordered for display; archived
// categories are included so callers can decide whether to filter them.
func ListCategories(conn *sql.DB) ([]model.Category, error) {
	rows, err := conn.Query(
		`SELECT id, name_es, name_en, bucket, sort_order, archived
		 FROM categories ORDER BY sort_order, id`,
	)
	if err != nil {
		return nil, fmt.Errorf("db: list categories: %w", err)
	}
	defer rows.Close()

	var categories []model.Category
	for rows.Next() {
		var c model.Category
		var archived int
		if err := rows.Scan(&c.ID, &c.NameES, &c.NameEN, &c.Bucket, &c.SortOrder, &archived); err != nil {
			return nil, fmt.Errorf("db: scan category: %w", err)
		}
		c.Archived = archived != 0
		categories = append(categories, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list categories: %w", err)
	}
	return categories, nil
}

// GetCategory returns a single category by id.
func GetCategory(conn *sql.DB, id int64) (model.Category, error) {
	row := conn.QueryRow(
		`SELECT id, name_es, name_en, bucket, sort_order, archived FROM categories WHERE id = ?`,
		id,
	)
	var c model.Category
	var archived int
	if err := row.Scan(&c.ID, &c.NameES, &c.NameEN, &c.Bucket, &c.SortOrder, &archived); err != nil {
		if err == sql.ErrNoRows {
			return model.Category{}, err
		}
		return model.Category{}, fmt.Errorf("db: get category: %w", err)
	}
	c.Archived = archived != 0
	return c, nil
}

// CreateCategory inserts a new category, placing it after every existing one
// in sort order, and returns its id.
func CreateCategory(conn *sql.DB, c model.Category) (int64, error) {
	var maxSort sql.NullInt64
	if err := conn.QueryRow(`SELECT MAX(sort_order) FROM categories`).Scan(&maxSort); err != nil {
		return 0, fmt.Errorf("db: create category: %w", err)
	}
	sortOrder := int(maxSort.Int64) + 1

	res, err := conn.Exec(
		`INSERT INTO categories (name_es, name_en, bucket, sort_order, archived) VALUES (?, ?, ?, ?, ?)`,
		c.NameES, c.NameEN, c.Bucket, sortOrder, boolToInt(c.Archived),
	)
	if err != nil {
		return 0, fmt.Errorf("db: create category: %w", err)
	}
	return res.LastInsertId()
}

// UpdateCategory updates a category's names, bucket and archived flag.
// sort_order is left untouched.
func UpdateCategory(conn *sql.DB, c model.Category) error {
	_, err := conn.Exec(
		`UPDATE categories SET name_es = ?, name_en = ?, bucket = ?, archived = ? WHERE id = ?`,
		c.NameES, c.NameEN, c.Bucket, boolToInt(c.Archived), c.ID,
	)
	if err != nil {
		return fmt.Errorf("db: update category: %w", err)
	}
	return nil
}

// ListIncomeSources returns all income sources ordered by id.
func ListIncomeSources(conn *sql.DB) ([]model.IncomeSource, error) {
	rows, err := conn.Query(
		`SELECT id, name, amount, recurrence, month, active FROM income_sources ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("db: list income sources: %w", err)
	}
	defer rows.Close()

	var sources []model.IncomeSource
	for rows.Next() {
		s, err := scanIncomeSource(rows)
		if err != nil {
			return nil, err
		}
		sources = append(sources, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list income sources: %w", err)
	}
	return sources, nil
}

// GetIncomeSource returns a single income source by id.
func GetIncomeSource(conn *sql.DB, id int64) (model.IncomeSource, error) {
	row := conn.QueryRow(
		`SELECT id, name, amount, recurrence, month, active FROM income_sources WHERE id = ?`,
		id,
	)
	return scanIncomeSource(row)
}

// CreateIncomeSource inserts a new income source and returns its id.
func CreateIncomeSource(conn *sql.DB, s model.IncomeSource) (int64, error) {
	month := sql.NullString{String: s.Month, Valid: s.Month != ""}
	res, err := conn.Exec(
		`INSERT INTO income_sources (name, amount, recurrence, month, active) VALUES (?, ?, ?, ?, ?)`,
		s.Name, s.Amount, s.Recurrence, month, boolToInt(s.Active),
	)
	if err != nil {
		return 0, fmt.Errorf("db: create income source: %w", err)
	}
	return res.LastInsertId()
}

// UpdateIncomeSource updates an existing income source by id.
func UpdateIncomeSource(conn *sql.DB, s model.IncomeSource) error {
	month := sql.NullString{String: s.Month, Valid: s.Month != ""}
	_, err := conn.Exec(
		`UPDATE income_sources SET name = ?, amount = ?, recurrence = ?, month = ?, active = ? WHERE id = ?`,
		s.Name, s.Amount, s.Recurrence, month, boolToInt(s.Active), s.ID,
	)
	if err != nil {
		return fmt.Errorf("db: update income source: %w", err)
	}
	return nil
}

// DeleteIncomeSource removes an income source by id.
func DeleteIncomeSource(conn *sql.DB, id int64) error {
	if _, err := conn.Exec(`DELETE FROM income_sources WHERE id = ?`, id); err != nil {
		return fmt.Errorf("db: delete income source: %w", err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanIncomeSource(row rowScanner) (model.IncomeSource, error) {
	var s model.IncomeSource
	var month sql.NullString
	var active int
	if err := row.Scan(&s.ID, &s.Name, &s.Amount, &s.Recurrence, &month, &active); err != nil {
		if err == sql.ErrNoRows {
			return model.IncomeSource{}, err
		}
		return model.IncomeSource{}, fmt.Errorf("db: scan income source: %w", err)
	}
	s.Month = month.String
	s.Active = active != 0
	return s, nil
}

// ListDebts returns all debts ordered by id.
func ListDebts(conn *sql.DB) ([]model.Debt, error) {
	rows, err := conn.Query(
		`SELECT id, name, balance, apr, min_payment, notes, active FROM debts ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("db: list debts: %w", err)
	}
	defer rows.Close()

	var debts []model.Debt
	for rows.Next() {
		d, err := scanDebt(rows)
		if err != nil {
			return nil, err
		}
		debts = append(debts, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list debts: %w", err)
	}
	return debts, nil
}

// GetDebt returns a single debt by id.
func GetDebt(conn *sql.DB, id int64) (model.Debt, error) {
	row := conn.QueryRow(
		`SELECT id, name, balance, apr, min_payment, notes, active FROM debts WHERE id = ?`,
		id,
	)
	return scanDebt(row)
}

// CreateDebt inserts a new debt and returns its id.
func CreateDebt(conn *sql.DB, d model.Debt) (int64, error) {
	res, err := conn.Exec(
		`INSERT INTO debts (name, balance, apr, min_payment, notes, active) VALUES (?, ?, ?, ?, ?, ?)`,
		d.Name, d.Balance, d.APR, d.MinPayment, d.Notes, boolToInt(d.Active),
	)
	if err != nil {
		return 0, fmt.Errorf("db: create debt: %w", err)
	}
	return res.LastInsertId()
}

// UpdateDebt updates an existing debt by id.
func UpdateDebt(conn *sql.DB, d model.Debt) error {
	_, err := conn.Exec(
		`UPDATE debts SET name = ?, balance = ?, apr = ?, min_payment = ?, notes = ?, active = ? WHERE id = ?`,
		d.Name, d.Balance, d.APR, d.MinPayment, d.Notes, boolToInt(d.Active), d.ID,
	)
	if err != nil {
		return fmt.Errorf("db: update debt: %w", err)
	}
	return nil
}

// DeleteDebt removes a debt by id.
func DeleteDebt(conn *sql.DB, id int64) error {
	if _, err := conn.Exec(`DELETE FROM debts WHERE id = ?`, id); err != nil {
		return fmt.Errorf("db: delete debt: %w", err)
	}
	return nil
}

func scanDebt(row rowScanner) (model.Debt, error) {
	var d model.Debt
	var active int
	if err := row.Scan(&d.ID, &d.Name, &d.Balance, &d.APR, &d.MinPayment, &d.Notes, &active); err != nil {
		if err == sql.ErrNoRows {
			return model.Debt{}, err
		}
		return model.Debt{}, fmt.Errorf("db: scan debt: %w", err)
	}
	d.Active = active != 0
	return d, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullInt64(p *int64) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *p, Valid: true}
}

// ListRecurringExpenses returns all recurring expense definitions ordered by id.
func ListRecurringExpenses(conn *sql.DB) ([]model.RecurringExpense, error) {
	rows, err := conn.Query(
		`SELECT id, name, category_id, amount, day_of_month, active FROM recurring_expenses ORDER BY id`,
	)
	if err != nil {
		return nil, fmt.Errorf("db: list recurring expenses: %w", err)
	}
	defer rows.Close()

	var list []model.RecurringExpense
	for rows.Next() {
		re, err := scanRecurringExpense(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, re)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list recurring expenses: %w", err)
	}
	return list, nil
}

// GetRecurringExpense returns a single recurring expense definition by id.
func GetRecurringExpense(conn *sql.DB, id int64) (model.RecurringExpense, error) {
	row := conn.QueryRow(
		`SELECT id, name, category_id, amount, day_of_month, active FROM recurring_expenses WHERE id = ?`,
		id,
	)
	return scanRecurringExpense(row)
}

// CreateRecurringExpense inserts a new recurring expense definition and returns its id.
func CreateRecurringExpense(conn *sql.DB, re model.RecurringExpense) (int64, error) {
	res, err := conn.Exec(
		`INSERT INTO recurring_expenses (name, category_id, amount, day_of_month, active) VALUES (?, ?, ?, ?, ?)`,
		re.Name, re.CategoryID, re.Amount, re.DayOfMonth, boolToInt(re.Active),
	)
	if err != nil {
		return 0, fmt.Errorf("db: create recurring expense: %w", err)
	}
	return res.LastInsertId()
}

// UpdateRecurringExpense updates an existing recurring expense definition by id.
// It only affects future materialization; already-materialized expense rows
// for past/current months are left untouched.
func UpdateRecurringExpense(conn *sql.DB, re model.RecurringExpense) error {
	_, err := conn.Exec(
		`UPDATE recurring_expenses SET name = ?, category_id = ?, amount = ?, day_of_month = ?, active = ? WHERE id = ?`,
		re.Name, re.CategoryID, re.Amount, re.DayOfMonth, boolToInt(re.Active), re.ID,
	)
	if err != nil {
		return fmt.Errorf("db: update recurring expense: %w", err)
	}
	return nil
}

// DeleteRecurringExpense removes a recurring expense definition by id.
// Already-materialized expense rows referencing it are left in place.
func DeleteRecurringExpense(conn *sql.DB, id int64) error {
	if _, err := conn.Exec(`DELETE FROM recurring_expenses WHERE id = ?`, id); err != nil {
		return fmt.Errorf("db: delete recurring expense: %w", err)
	}
	return nil
}

func scanRecurringExpense(row rowScanner) (model.RecurringExpense, error) {
	var re model.RecurringExpense
	var active int
	if err := row.Scan(&re.ID, &re.Name, &re.CategoryID, &re.Amount, &re.DayOfMonth, &active); err != nil {
		if err == sql.ErrNoRows {
			return model.RecurringExpense{}, err
		}
		return model.RecurringExpense{}, fmt.Errorf("db: scan recurring expense: %w", err)
	}
	re.Active = active != 0
	return re, nil
}

const expenseColumns = `id, date, month, category_id, debt_id, description, amount, kind, recurring_id, status`

// ListExpensesByMonth returns status='registrado' expenses for month, optionally
// filtered by categoryID (0 = any) and kind ("" = any).
func ListExpensesByMonth(conn *sql.DB, month string, categoryID int64, kind string) ([]model.Expense, error) {
	query := `SELECT ` + expenseColumns + ` FROM expenses WHERE month = ? AND status = ?`
	args := []any{month, model.StatusRegistrado}
	if categoryID > 0 {
		query += ` AND category_id = ?`
		args = append(args, categoryID)
	}
	if kind != "" {
		query += ` AND kind = ?`
		args = append(args, kind)
	}
	query += ` ORDER BY date, id`

	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("db: list expenses: %w", err)
	}
	defer rows.Close()

	var list []model.Expense
	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list expenses: %w", err)
	}
	return list, nil
}

// SumRegisteredExpensesByCategory returns the all-time total of status='registrado'
// expenses posted to categoryID (used for the emergency-fund cumulative figure).
func SumRegisteredExpensesByCategory(conn *sql.DB, categoryID int64) (int64, error) {
	var total sql.NullInt64
	err := conn.QueryRow(
		`SELECT SUM(amount) FROM expenses WHERE category_id = ? AND status = ?`,
		categoryID, model.StatusRegistrado,
	).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("db: sum registered expenses by category: %w", err)
	}
	return total.Int64, nil
}

// ListAllExpensesByMonth returns every expense for month regardless of kind or
// status — used by internal/budget for the Comprometido/CargaDeuda math,
// which counts committed spend across both statuses.
func ListAllExpensesByMonth(conn *sql.DB, month string) ([]model.Expense, error) {
	rows, err := conn.Query(`SELECT `+expenseColumns+` FROM expenses WHERE month = ? ORDER BY date, id`, month)
	if err != nil {
		return nil, fmt.Errorf("db: list all expenses: %w", err)
	}
	defer rows.Close()

	var list []model.Expense
	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list all expenses: %w", err)
	}
	return list, nil
}

// ListExpectedExpenses returns status='esperado' expenses for fromMonth and any later month.
func ListExpectedExpenses(conn *sql.DB, fromMonth string) ([]model.Expense, error) {
	rows, err := conn.Query(
		`SELECT `+expenseColumns+` FROM expenses WHERE status = ? AND month >= ? ORDER BY month, date, id`,
		model.StatusEsperado, fromMonth,
	)
	if err != nil {
		return nil, fmt.Errorf("db: list expected expenses: %w", err)
	}
	defer rows.Close()

	var list []model.Expense
	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list expected expenses: %w", err)
	}
	return list, nil
}

// GetExpense returns a single expense by id.
func GetExpense(conn *sql.DB, id int64) (model.Expense, error) {
	row := conn.QueryRow(`SELECT `+expenseColumns+` FROM expenses WHERE id = ?`, id)
	return scanExpense(row)
}

func getExpenseTx(tx *sql.Tx, id int64) (model.Expense, error) {
	row := tx.QueryRow(`SELECT `+expenseColumns+` FROM expenses WHERE id = ?`, id)
	return scanExpense(row)
}

// adjustDebtBalance applies delta to a debt's balance. Negative delta
// (a payment) is floored at 0; positive delta (reversing a payment) is not,
// per the plan's "reverse/adjust accordingly" rule.
func adjustDebtBalance(tx *sql.Tx, debtID int64, delta int64) error {
	if delta < 0 {
		_, err := tx.Exec(`UPDATE debts SET balance = MAX(0, balance + ?) WHERE id = ?`, delta, debtID)
		return err
	}
	_, err := tx.Exec(`UPDATE debts SET balance = balance + ? WHERE id = ?`, delta, debtID)
	return err
}

// CreateExpense inserts a new expense and returns its id. If it is a
// registered expense linked to a debt, the debt's balance is decremented
// (floored at 0) in the same transaction.
func CreateExpense(conn *sql.DB, e model.Expense) (int64, error) {
	tx, err := conn.Begin()
	if err != nil {
		return 0, fmt.Errorf("db: begin create expense: %w", err)
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		`INSERT INTO expenses (date, month, category_id, debt_id, description, amount, kind, recurring_id, status)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Date, e.Month, e.CategoryID, nullInt64(e.DebtID), e.Description, e.Amount, e.Kind, nullInt64(e.RecurringID), e.Status,
	)
	if err != nil {
		return 0, fmt.Errorf("db: create expense: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("db: create expense: %w", err)
	}

	if e.DebtID != nil && e.Status == model.StatusRegistrado {
		if err := adjustDebtBalance(tx, *e.DebtID, -e.Amount); err != nil {
			return 0, fmt.Errorf("db: create expense: adjust debt balance: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("db: create expense: %w", err)
	}
	return id, nil
}

// UpdateExpense updates date, month, category, debt link, description, amount
// and status of an existing expense (kind and recurring_id are preserved so a
// materialized instance keeps its origin classification). Any debt-balance
// effect from the old row is reversed before the new one is applied.
func UpdateExpense(conn *sql.DB, e model.Expense) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("db: begin update expense: %w", err)
	}
	defer tx.Rollback()

	old, err := getExpenseTx(tx, e.ID)
	if err != nil {
		return fmt.Errorf("db: update expense: load old: %w", err)
	}

	if old.DebtID != nil && old.Status == model.StatusRegistrado {
		if err := adjustDebtBalance(tx, *old.DebtID, old.Amount); err != nil {
			return fmt.Errorf("db: update expense: reverse old debt balance: %w", err)
		}
	}

	_, err = tx.Exec(
		`UPDATE expenses SET date = ?, month = ?, category_id = ?, debt_id = ?, description = ?, amount = ?, status = ? WHERE id = ?`,
		e.Date, e.Month, e.CategoryID, nullInt64(e.DebtID), e.Description, e.Amount, e.Status, e.ID,
	)
	if err != nil {
		return fmt.Errorf("db: update expense: %w", err)
	}

	if e.DebtID != nil && e.Status == model.StatusRegistrado {
		if err := adjustDebtBalance(tx, *e.DebtID, -e.Amount); err != nil {
			return fmt.Errorf("db: update expense: apply new debt balance: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: update expense: %w", err)
	}
	return nil
}

// DeleteExpense removes an expense by id, reversing any debt-balance effect it had.
func DeleteExpense(conn *sql.DB, id int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("db: begin delete expense: %w", err)
	}
	defer tx.Rollback()

	old, err := getExpenseTx(tx, id)
	if err != nil {
		return fmt.Errorf("db: delete expense: load old: %w", err)
	}

	if _, err := tx.Exec(`DELETE FROM expenses WHERE id = ?`, id); err != nil {
		return fmt.Errorf("db: delete expense: %w", err)
	}

	if old.DebtID != nil && old.Status == model.StatusRegistrado {
		if err := adjustDebtBalance(tx, *old.DebtID, old.Amount); err != nil {
			return fmt.Errorf("db: delete expense: reverse debt balance: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: delete expense: %w", err)
	}
	return nil
}

// RegisterExpense converts an esperado expense to registrado in place (same
// date/amount), applying the debt-balance decrement if it is debt-linked.
// A no-op if the expense is not currently esperado.
func RegisterExpense(conn *sql.DB, id int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("db: begin register expense: %w", err)
	}
	defer tx.Rollback()

	old, err := getExpenseTx(tx, id)
	if err != nil {
		return fmt.Errorf("db: register expense: load: %w", err)
	}
	if old.Status != model.StatusEsperado {
		return tx.Commit()
	}

	if _, err := tx.Exec(`UPDATE expenses SET status = ? WHERE id = ?`, model.StatusRegistrado, id); err != nil {
		return fmt.Errorf("db: register expense: %w", err)
	}

	if old.DebtID != nil {
		if err := adjustDebtBalance(tx, *old.DebtID, -old.Amount); err != nil {
			return fmt.Errorf("db: register expense: adjust debt balance: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: register expense: %w", err)
	}
	return nil
}

func scanExpense(row rowScanner) (model.Expense, error) {
	var e model.Expense
	var debtID, recurringID sql.NullInt64
	if err := row.Scan(&e.ID, &e.Date, &e.Month, &e.CategoryID, &debtID, &e.Description, &e.Amount, &e.Kind, &recurringID, &e.Status); err != nil {
		if err == sql.ErrNoRows {
			return model.Expense{}, err
		}
		return model.Expense{}, fmt.Errorf("db: scan expense: %w", err)
	}
	if debtID.Valid {
		v := debtID.Int64
		e.DebtID = &v
	}
	if recurringID.Valid {
		v := recurringID.Int64
		e.RecurringID = &v
	}
	return e, nil
}

// ListAllocations returns all planned amounts for month.
func ListAllocations(conn *sql.DB, month string) ([]model.Allocation, error) {
	rows, err := conn.Query(
		`SELECT id, month, category_id, planned_amount FROM allocations WHERE month = ?`,
		month,
	)
	if err != nil {
		return nil, fmt.Errorf("db: list allocations: %w", err)
	}
	defer rows.Close()

	var list []model.Allocation
	for rows.Next() {
		var a model.Allocation
		if err := rows.Scan(&a.ID, &a.Month, &a.CategoryID, &a.PlannedAmount); err != nil {
			return nil, fmt.Errorf("db: scan allocation: %w", err)
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list allocations: %w", err)
	}
	return list, nil
}

// UpsertAllocation creates or overwrites the planned amount for a
// month/category pair.
func UpsertAllocation(conn *sql.DB, a model.Allocation) error {
	_, err := conn.Exec(
		`INSERT INTO allocations (month, category_id, planned_amount) VALUES (?, ?, ?)
		 ON CONFLICT(month, category_id) DO UPDATE SET planned_amount = excluded.planned_amount`,
		a.Month, a.CategoryID, a.PlannedAmount,
	)
	if err != nil {
		return fmt.Errorf("db: upsert allocation: %w", err)
	}
	return nil
}

// CopyAllocations copies each planned amount from fromMonth into toMonth, but
// only for categories that have no allocation row yet in toMonth — it never
// overwrites a value the user already set for toMonth.
func CopyAllocations(conn *sql.DB, fromMonth, toMonth string) error {
	source, err := ListAllocations(conn, fromMonth)
	if err != nil {
		return err
	}
	if len(source) == 0 {
		return nil
	}

	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("db: begin copy allocations: %w", err)
	}
	defer tx.Rollback()

	for _, a := range source {
		_, err := tx.Exec(
			`INSERT INTO allocations (month, category_id, planned_amount)
			 SELECT ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM allocations WHERE month = ? AND category_id = ?)`,
			toMonth, a.CategoryID, a.PlannedAmount, toMonth, a.CategoryID,
		)
		if err != nil {
			return fmt.Errorf("db: copy allocations: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: copy allocations: %w", err)
	}
	return nil
}

// MaterializeMonth ensures every active recurring expense has exactly one
// expenses row for month (kind='programado'), inserting missing ones. Status
// is 'registrado' for the current month or earlier, 'esperado' for a future
// month. Safe to call repeatedly for the same month.
func MaterializeMonth(conn *sql.DB, month string) error {
	recs, err := ListRecurringExpenses(conn)
	if err != nil {
		return err
	}

	status := model.StatusRegistrado
	if month > time.Now().Format("2006-01") {
		status = model.StatusEsperado
	}

	for _, re := range recs {
		if !re.Active {
			continue
		}

		var exists int
		err := conn.QueryRow(
			`SELECT COUNT(*) FROM expenses WHERE recurring_id = ? AND month = ?`,
			re.ID, month,
		).Scan(&exists)
		if err != nil {
			return fmt.Errorf("db: materialize month: check existing: %w", err)
		}
		if exists > 0 {
			continue
		}

		date := fmt.Sprintf("%s-%02d", month, re.DayOfMonth)
		_, err = conn.Exec(
			`INSERT INTO expenses (date, month, category_id, debt_id, description, amount, kind, recurring_id, status)
			 VALUES (?, ?, ?, NULL, ?, ?, ?, ?, ?)`,
			date, month, re.CategoryID, re.Name, re.Amount, model.KindProgramado, re.ID, status,
		)
		if err != nil {
			return fmt.Errorf("db: materialize month: insert: %w", err)
		}
	}
	return nil
}

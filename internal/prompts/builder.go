// Package prompts builds copy-paste Markdown prompt packages summarizing
// Cartera's financial data for an external AI agent. No API calls are made
// from here — these are pure string builders (no DB access) so the handler
// layer can unit test their output against known fixtures.
package prompts

import (
	"fmt"
	"strings"

	"cartera/internal/model"
)

// CategoryFigure is one category's planned vs actual for a single month.
type CategoryFigure struct {
	Name    string
	Planned int64
	Actual  int64
}

// MonthFigures is one month's figures for the data snapshot.
type MonthFigures struct {
	Month        string
	IngresoTotal int64
	Libre        int64
	Categories   []CategoryFigure
}

// DebtFigure is one debt's figures for the data snapshot.
type DebtFigure struct {
	Name       string
	Balance    int64
	APR        float64
	MinPayment int64
}

// ExpectedFigure is one upcoming expected expense.
type ExpectedFigure struct {
	Month       string
	Description string
	Amount      int64
}

// Data is the common financial snapshot every package is built from. Months
// must be ordered oldest to newest.
type Data struct {
	Lang             string // "es" | "en"
	Months           []MonthFigures
	Debts            []DebtFigure
	ExpectedUpcoming []ExpectedFigure

	SavingsRatePercent  float64 // 3-month avg ahorro / income
	DebtToIncomePercent float64 // current month CargaDeuda / income
	EmergencyFundMonths float64 // Fondo de emergencia cumulative / avg essential spend
}

func es(d Data) bool { return d.Lang != "en" }

func heading(d Data, esText, enText string) string {
	if es(d) {
		return esText
	}
	return enText
}

// AlivioDeuda: role = debt counselor familiar with snowball/avalanche research.
func AlivioDeuda(d Data) string {
	var b strings.Builder
	title := heading(d, "Paquete: Alivio de deuda", "Package: Debt relief")
	writeHeader(&b, title)

	writeSection(&b, d, "Rol e instrucciones", "Role and instructions")
	if es(d) {
		b.WriteString("Actúa como un asesor de deudas familiarizado con la investigación conductual sobre los métodos \"bola de nieve\" (menor saldo primero) y \"avalancha\" (mayor tasa primero). Analiza los datos de abajo y propón un plan concreto para liberar flujo de efectivo destinado a pagar deudas más rápido.\n\n")
	} else {
		b.WriteString("Act as a debt counselor familiar with the behavioral research on the \"snowball\" (smallest balance first) and \"avalanche\" (highest rate first) methods. Analyze the data below and propose a concrete plan to free up cash flow for faster debt payoff.\n\n")
	}

	writeSection(&b, d, "Datos financieros", "Financial data")
	writeIncomeAndSpendTrend(&b, d)
	writeDebtsTable(&b, d)

	writeSection(&b, d, "Preguntas específicas", "Specific questions")
	if es(d) {
		b.WriteString("1. ¿Qué hábitos de gasto (por categoría) podría reducir para liberar más efectivo hacia el pago de deudas?\n" +
			"2. Dado este perfil de deudas y de gasto, ¿el método bola de nieve o el método avalancha se ajusta mejor a mis probabilidades reales de éxito?\n" +
			"3. ¿Cuánto pago extra mensual sería razonable destinar a deudas sin comprometer los gastos esenciales?\n" +
			"4. ¿Hay alguna deuda que debería priorizarse por su tasa de interés, independientemente del método elegido?\n\n")
	} else {
		b.WriteString("1. Which spending habits (by category) could I cut to free up more cash for debt payments?\n" +
			"2. Given this debt and spending profile, does the snowball or avalanche method better fit my real odds of success?\n" +
			"3. How much extra monthly payment toward debt is reasonable without compromising essential spending?\n" +
			"4. Is there any debt that should be prioritized by interest rate regardless of the chosen method?\n\n")
	}

	writeResponseFormat(&b, d)
	return b.String()
}

// PlanMensual: role = budget planner.
func PlanMensual(d Data) string {
	var b strings.Builder
	writeHeader(&b, heading(d, "Paquete: Plan mensual", "Package: Monthly plan"))

	writeSection(&b, d, "Rol e instrucciones", "Role and instructions")
	if es(d) {
		b.WriteString("Actúa como un planificador de presupuesto personal. Usa el promedio histórico por categoría y los gastos esperados próximos para proponer una distribución (\"envelope budgeting\") del ingreso del próximo mes.\n\n")
	} else {
		b.WriteString("Act as a personal budget planner. Use the historical per-category averages and the upcoming expected expenses to propose an envelope-budgeting allocation for next month's income.\n\n")
	}

	writeSection(&b, d, "Datos financieros", "Financial data")
	writeCategoryAverages(&b, d)
	writeExpectedUpcoming(&b, d)

	writeSection(&b, d, "Preguntas específicas", "Specific questions")
	if es(d) {
		b.WriteString("1. ¿Cómo debería distribuirse el ingreso del próximo mes entre las categorías, de modo que la suma iguale el ingreso total?\n" +
			"2. ¿Qué razonamiento sustenta el monto asignado a cada categoría?\n" +
			"3. ¿Los gastos esperados próximos requieren ajustar alguna categoría este mes?\n\n")
	} else {
		b.WriteString("1. How should next month's income be allocated across categories so the total equals income?\n" +
			"2. What reasoning supports the amount assigned to each category?\n" +
			"3. Do the upcoming expected expenses require adjusting any category this month?\n\n")
	}

	writeResponseFormat(&b, d)
	return b.String()
}

// AreasProblema: role = financial auditor.
func AreasProblema(d Data) string {
	var b strings.Builder
	writeHeader(&b, heading(d, "Paquete: Áreas problema", "Package: Problem areas"))

	writeSection(&b, d, "Rol e instrucciones", "Role and instructions")
	if es(d) {
		b.WriteString("Actúa como un auditor financiero. Revisa las desviaciones entre lo planeado y lo real, y las categorías que se han excedido de forma recurrente.\n\n")
	} else {
		b.WriteString("Act as a financial auditor. Review the deviations between planned and actual spend, and any categories that have gone over budget repeatedly.\n\n")
	}

	writeSection(&b, d, "Datos financieros", "Financial data")
	writeDeviations(&b, d)

	writeSection(&b, d, "Preguntas específicas", "Specific questions")
	if es(d) {
		b.WriteString("1. ¿Cuáles son las 3 áreas de gasto más problemáticas?\n" +
			"2. ¿Cuáles podrían ser las causas más probables de cada desviación?\n" +
			"3. ¿Qué acciones correctivas concretas recomiendas para el próximo mes?\n\n")
	} else {
		b.WriteString("1. What are the 3 biggest problem spending areas?\n" +
			"2. What are the most likely causes behind each deviation?\n" +
			"3. What concrete corrective actions do you recommend for next month?\n\n")
	}

	writeResponseFormat(&b, d)
	return b.String()
}

// EstabilidadLargoPlazo: role = long-term financial planner (Mexican context).
func EstabilidadLargoPlazo(d Data) string {
	var b strings.Builder
	writeHeader(&b, heading(d, "Paquete: Estabilidad a largo plazo", "Package: Long-term stability"))

	writeSection(&b, d, "Rol e instrucciones", "Role and instructions")
	if es(d) {
		b.WriteString("Actúa como un planificador financiero de largo plazo con contexto mexicano (fondo de emergencia, CETES y otros instrumentos como conceptos generales — sin recomendar productos específicos). Usa las métricas de abajo para proponer una hoja de ruta.\n\n")
	} else {
		b.WriteString("Act as a long-term financial planner with Mexican context (emergency fund, CETES and similar instruments as general concepts only — no specific product recommendations). Use the metrics below to propose a roadmap.\n\n")
	}

	writeSection(&b, d, "Datos financieros", "Financial data")
	if es(d) {
		fmt.Fprintf(&b, "- Tasa de ahorro (promedio 3 meses): %.1f%%\n", d.SavingsRatePercent)
		fmt.Fprintf(&b, "- Deuda respecto al ingreso (mes actual): %.1f%%\n", d.DebtToIncomePercent)
		fmt.Fprintf(&b, "- Cobertura del fondo de emergencia: %.1f meses de gasto esencial\n\n", d.EmergencyFundMonths)
	} else {
		fmt.Fprintf(&b, "- Savings rate (3-month avg): %.1f%%\n", d.SavingsRatePercent)
		fmt.Fprintf(&b, "- Debt-to-income (current month): %.1f%%\n", d.DebtToIncomePercent)
		fmt.Fprintf(&b, "- Emergency fund coverage: %.1f months of essential spend\n\n", d.EmergencyFundMonths)
	}
	writeIncomeAndSpendTrend(&b, d)
	writeDebtsTable(&b, d)

	writeSection(&b, d, "Preguntas específicas", "Specific questions")
	if es(d) {
		b.WriteString("1. ¿Cuál sería una hoja de ruta priorizada para los próximos 6, 12 y 24 meses?\n" +
			"2. Dada la cobertura actual del fondo de emergencia, ¿qué tan urgente es reforzarlo antes de invertir?\n" +
			"3. ¿Qué conceptos generales (no productos específicos) debería investigar para el siguiente paso de mi plan financiero?\n\n")
	} else {
		b.WriteString("1. What would a prioritized roadmap for the next 6, 12, and 24 months look like?\n" +
			"2. Given the current emergency fund coverage, how urgent is it to strengthen it before investing?\n" +
			"3. What general concepts (not specific products) should I research for the next step of my financial plan?\n\n")
	}

	writeResponseFormat(&b, d)
	return b.String()
}

func writeHeader(b *strings.Builder, title string) {
	fmt.Fprintf(b, "# %s\n\n", title)
}

func writeSection(b *strings.Builder, d Data, esTitle, enTitle string) {
	fmt.Fprintf(b, "## %s\n\n", heading(d, esTitle, enTitle))
}

func writeResponseFormat(b *strings.Builder, d Data) {
	writeSection(b, d, "Formato de respuesta deseado", "Desired response format")
	if es(d) {
		b.WriteString("- Responde en viñetas breves y accionables.\n" +
			"- Usa montos en pesos mexicanos (MXN) cuando corresponda.\n" +
			"- Evita relleno; ve directo a la recomendación.\n")
	} else {
		b.WriteString("- Answer in short, actionable bullet points.\n" +
			"- Use Mexican peso (MXN) amounts where relevant.\n" +
			"- Avoid filler; go straight to the recommendation.\n")
	}
}

func writeIncomeAndSpendTrend(b *strings.Builder, d Data) {
	if es(d) {
		b.WriteString("| Mes | Ingreso | Libre |\n|---|---|---|\n")
	} else {
		b.WriteString("| Month | Income | Free |\n|---|---|---|\n")
	}
	for _, m := range d.Months {
		fmt.Fprintf(b, "| %s | %s | %s |\n", m.Month, model.FormatMXN(m.IngresoTotal), model.FormatMXN(m.Libre))
	}
	b.WriteString("\n")
}

func writeDebtsTable(b *strings.Builder, d Data) {
	if len(d.Debts) == 0 {
		return
	}
	if es(d) {
		b.WriteString("| Deuda | Saldo | Tasa | Pago mínimo |\n|---|---|---|---|\n")
	} else {
		b.WriteString("| Debt | Balance | Rate | Min. payment |\n|---|---|---|---|\n")
	}
	for _, dbt := range d.Debts {
		fmt.Fprintf(b, "| %s | %s | %.2f%% | %s |\n", dbt.Name, model.FormatMXN(dbt.Balance), dbt.APR, model.FormatMXN(dbt.MinPayment))
	}
	b.WriteString("\n")
}

func writeExpectedUpcoming(b *strings.Builder, d Data) {
	if len(d.ExpectedUpcoming) == 0 {
		return
	}
	if es(d) {
		b.WriteString("Gastos esperados próximos:\n\n")
	} else {
		b.WriteString("Upcoming expected expenses:\n\n")
	}
	for _, e := range d.ExpectedUpcoming {
		fmt.Fprintf(b, "- %s (%s): %s\n", e.Description, e.Month, model.FormatMXN(e.Amount))
	}
	b.WriteString("\n")
}

// writeCategoryAverages aggregates each category's planned/actual across all
// months in Data into a single average-per-month row.
func writeCategoryAverages(b *strings.Builder, d Data) {
	type totals struct {
		planned, actual int64
		months          int
	}
	byName := map[string]*totals{}
	var order []string
	for _, m := range d.Months {
		for _, c := range m.Categories {
			t, ok := byName[c.Name]
			if !ok {
				t = &totals{}
				byName[c.Name] = t
				order = append(order, c.Name)
			}
			t.planned += c.Planned
			t.actual += c.Actual
			t.months++
		}
	}

	if es(d) {
		b.WriteString("| Categoría | Planeado prom. | Real prom. |\n|---|---|---|\n")
	} else {
		b.WriteString("| Category | Avg. planned | Avg. actual |\n|---|---|---|\n")
	}
	for _, name := range order {
		t := byName[name]
		months := int64(t.months)
		if months == 0 {
			months = 1
		}
		fmt.Fprintf(b, "| %s | %s | %s |\n", name, model.FormatMXN(t.planned/months), model.FormatMXN(t.actual/months))
	}
	b.WriteString("\n")
}

// writeDeviations lists, per category, the total actual-minus-planned
// deviation across all months, and how many of those months were over
// budget — the closest thing to an over-budget "streak" the prompt exposes.
func writeDeviations(b *strings.Builder, d Data) {
	type totals struct {
		deviation  int64
		overMonths int
		months     int
	}
	byName := map[string]*totals{}
	var order []string
	for _, m := range d.Months {
		for _, c := range m.Categories {
			t, ok := byName[c.Name]
			if !ok {
				t = &totals{}
				byName[c.Name] = t
				order = append(order, c.Name)
			}
			t.deviation += c.Actual - c.Planned
			t.months++
			if c.Actual > c.Planned {
				t.overMonths++
			}
		}
	}

	if es(d) {
		b.WriteString("| Categoría | Desviación total | Meses sobre presupuesto |\n|---|---|---|\n")
	} else {
		b.WriteString("| Category | Total deviation | Months over budget |\n|---|---|---|\n")
	}
	for _, name := range order {
		t := byName[name]
		fmt.Fprintf(b, "| %s | %s | %d/%d |\n", name, model.FormatMXN(t.deviation), t.overMonths, t.months)
	}
	b.WriteString("\n")
}

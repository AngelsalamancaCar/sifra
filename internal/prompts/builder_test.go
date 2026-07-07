package prompts

import (
	"strings"
	"testing"
)

func sampleData() Data {
	return Data{
		Lang: "es",
		Months: []MonthFigures{
			{
				Month: "2026-06", IngresoTotal: 3000000, Libre: 500000,
				Categories: []CategoryFigure{
					{Name: "Vivienda", Planned: 800000, Actual: 800000},
					{Name: "Otros", Planned: 50000, Actual: 90000},
				},
			},
			{
				Month: "2026-07", IngresoTotal: 3000000, Libre: 214000,
				Categories: []CategoryFigure{
					{Name: "Vivienda", Planned: 800000, Actual: 800000},
					{Name: "Otros", Planned: 50000, Actual: 60000},
				},
			},
		},
		Debts: []DebtFigure{
			{Name: "TarjetaGrande", Balance: 1200000, APR: 29, MinPayment: 30000},
		},
		ExpectedUpcoming: []ExpectedFigure{
			{Month: "2026-08", Description: "Vacaciones", Amount: 500000},
		},
		SavingsRatePercent:  15.5,
		DebtToIncomePercent: 12.3,
		EmergencyFundMonths: 1.2,
	}
}

func TestAlivioDeudaContainsRealFigures(t *testing.T) {
	out := AlivioDeuda(sampleData())
	for _, want := range []string{"# Paquete: Alivio de deuda", "## Rol e instrucciones", "## Datos financieros", "## Preguntas específicas", "## Formato de respuesta deseado", "TarjetaGrande", "$12,000.00", "29.00%", "$300.00"} {
		if !strings.Contains(out, want) {
			t.Errorf("AlivioDeuda output missing %q\n---\n%s", want, out)
		}
	}
}

func TestPlanMensualContainsCategoryAverages(t *testing.T) {
	out := PlanMensual(sampleData())
	for _, want := range []string{"Vivienda", "Otros", "Vacaciones", "$5,000.00"} {
		if !strings.Contains(out, want) {
			t.Errorf("PlanMensual output missing %q\n---\n%s", want, out)
		}
	}
}

func TestAreasProblemaContainsDeviations(t *testing.T) {
	out := AreasProblema(sampleData())
	// Otros: (90000-50000) + (60000-50000) = 40000+10000 = 50000 deviation, over budget in 2/2 months.
	for _, want := range []string{"Otros", "2/2"} {
		if !strings.Contains(out, want) {
			t.Errorf("AreasProblema output missing %q\n---\n%s", want, out)
		}
	}
}

func TestEstabilidadLargoPlazoContainsMetrics(t *testing.T) {
	out := EstabilidadLargoPlazo(sampleData())
	for _, want := range []string{"15.5%", "12.3%", "1.2 meses"} {
		if !strings.Contains(out, want) {
			t.Errorf("EstabilidadLargoPlazo output missing %q\n---\n%s", want, out)
		}
	}
}

func TestBuildersSwitchToEnglish(t *testing.T) {
	data := sampleData()
	data.Lang = "en"
	out := AlivioDeuda(data)
	for _, want := range []string{"# Package: Debt relief", "## Role and instructions", "## Financial data", "## Specific questions", "## Desired response format"} {
		if !strings.Contains(out, want) {
			t.Errorf("English AlivioDeuda output missing %q\n---\n%s", want, out)
		}
	}
	if strings.Contains(out, "Rol e instrucciones") {
		t.Error("English output should not contain Spanish section headers")
	}
}

func TestNoPersonallyIdentifyingLabelsBeyondUserChosenNames(t *testing.T) {
	// Sanity check: the builders never emit anything beyond the given
	// figures/names — no hardcoded PII fields exist in the struct itself.
	out := PlanMensual(sampleData())
	if strings.Contains(out, "email") || strings.Contains(out, "@") {
		t.Error("prompt output should never contain contact-style identifiers")
	}
}

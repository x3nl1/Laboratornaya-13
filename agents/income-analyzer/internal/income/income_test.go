package income

import (
	"math"
	"testing"

	"github.com/sagapov/lab13/income-analyzer/internal/model"
)

func almostEqual(a, b, eps float64) bool {
	return math.Abs(a-b) < eps
}

func TestMonthlyPayment(t *testing.T) {
	tests := []struct {
		name   string
		amount float64
		term   int
		want   float64
		eps    float64
	}{
		// Аннуитет: P * r * (1+r)^n / ((1+r)^n - 1), r = 0.15/12 = 0.0125
		// 500000 на 24 мес. под 15% годовых -> 24243.32
		{"500k for 24 months", 500_000, 24, 24243.32, 0.5},
		// 100000 на 12 мес. под 15% годовых -> 9025.83
		{"100k for 12 months", 100_000, 12, 9025.83, 0.5},
		{"zero amount", 0, 12, 0, 0.001},
		{"zero term", 100_000, 0, 0, 0.001},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := MonthlyPayment(tc.amount, tc.term)
			if !almostEqual(got, tc.want, tc.eps) {
				t.Fatalf("got %.2f, want %.2f (±%.3f)", got, tc.want, tc.eps)
			}
		})
	}
}

func TestPTI(t *testing.T) {
	tests := []struct {
		name           string
		payment, income float64
		want           float64
	}{
		{"normal", 24000, 80000, 0.30},
		{"small payment", 10000, 100000, 0.10},
		{"zero income returns 1", 24000, 0, 1.0},
		{"negative income returns 1", 24000, -1, 1.0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := PTI(tc.payment, tc.income)
			if got != tc.want {
				t.Fatalf("got %.2f, want %.2f", got, tc.want)
			}
		})
	}
}

func TestDTI(t *testing.T) {
	tests := []struct {
		name                              string
		existingDebts, payment, income    float64
		want                              float64
	}{
		{"no existing debt", 0, 24000, 80000, 0.30},
		{"some debt", 12000, 24000, 80000, 0.45},
		{"all goes to debt", 80000, 0, 80000, 1.00},
		{"zero income", 12000, 24000, 0, 1.00},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DTI(tc.existingDebts, tc.payment, tc.income)
			if got != tc.want {
				t.Fatalf("got %.2f, want %.2f", got, tc.want)
			}
		})
	}
}

func TestStabilityByEmployment(t *testing.T) {
	tests := []struct {
		years int
		want  string
	}{
		{0, stabilityRisky},
		{1, stabilityRisky},
		{2, stabilityModerate},
		{4, stabilityModerate},
		{5, stabilityStable},
		{10, stabilityStable},
	}
	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			got := StabilityByEmployment(tc.years)
			if got != tc.want {
				t.Fatalf("years=%d: got %q, want %q", tc.years, got, tc.want)
			}
		})
	}
}

func TestAnalyze_FillsIncomeAnalysis(t *testing.T) {
	app := model.Application{
		Client: model.Client{
			MonthlyIncome:   85000,
			ExistingDebts:   12000,
			EmploymentYears: 5,
		},
		Request: model.Request{
			Amount:     500_000,
			TermMonths: 24,
		},
	}
	out := Analyze(app)
	if out.IncomeAnalysis.PTI <= 0 || out.IncomeAnalysis.PTI >= 1 {
		t.Fatalf("PTI out of expected range: %v", out.IncomeAnalysis.PTI)
	}
	if out.IncomeAnalysis.DTI <= out.IncomeAnalysis.PTI {
		t.Fatalf("DTI must include existing debts and be >= PTI")
	}
	if out.IncomeAnalysis.IncomeStability != stabilityStable {
		t.Fatalf("expected stable, got %q", out.IncomeAnalysis.IncomeStability)
	}
}

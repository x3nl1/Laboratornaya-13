// Package income реализует расчёт показателей доходов и долговой нагрузки.
//
// Использует общепринятые в банковском скоринге метрики:
//   - PTI (Payment-To-Income) — доля ежемесячного платежа в доходе клиента;
//   - DTI (Debt-To-Income)    — общая долговая нагрузка с учётом нового кредита.
package income

import (
	"math"

	"github.com/sagapov/lab13/income-analyzer/internal/model"
)

const (
	stabilityStable   = "stable"
	stabilityModerate = "moderate"
	stabilityRisky    = "risky"
)

// MonthlyPayment вычисляет аннуитетный платёж по кредиту.
//
// Используется упрощённая ставка по умолчанию (15% годовых),
// поскольку финальная ставка определяется только в decision-maker.
// Для целей PTI/DTI этого достаточно — нам нужен порядок величины.
func MonthlyPayment(amount float64, termMonths int) float64 {
	if termMonths <= 0 || amount <= 0 {
		return 0
	}
	const annualRate = 0.15
	monthlyRate := annualRate / 12
	if monthlyRate == 0 {
		return amount / float64(termMonths)
	}
	n := float64(termMonths)
	pow := math.Pow(1+monthlyRate, n)
	return amount * monthlyRate * pow / (pow - 1)
}

// PTI = monthly_payment / monthly_income.
// Чем меньше — тем лучше. Безопасный порог банка обычно ≤ 0.4.
func PTI(payment, income float64) float64 {
	if income <= 0 {
		return 1
	}
	return round2(payment / income)
}

// DTI = (existing_debts + new_payment) / monthly_income.
// Считает общую долговую нагрузку с учётом будущего платежа.
func DTI(existingDebts, payment, income float64) float64 {
	if income <= 0 {
		return 1
	}
	return round2((existingDebts + payment) / income)
}

// StabilityByEmployment — упрощённая шкала стабильности по стажу.
//
//   - >= 5 лет        — stable
//   - >= 2 лет        — moderate
//   - < 2 лет         — risky
func StabilityByEmployment(years int) string {
	switch {
	case years >= 5:
		return stabilityStable
	case years >= 2:
		return stabilityModerate
	default:
		return stabilityRisky
	}
}

// Analyze заполняет поле IncomeAnalysis на заявке.
// Чистая функция — удобна для табличных тестов.
func Analyze(app model.Application) model.Application {
	payment := MonthlyPayment(app.Request.Amount, app.Request.TermMonths)
	app.IncomeAnalysis = model.IncomeAnalysis{
		PTI:             PTI(payment, app.Client.MonthlyIncome),
		DTI:             DTI(app.Client.ExistingDebts, payment, app.Client.MonthlyIncome),
		IncomeStability: StabilityByEmployment(app.Client.EmploymentYears),
	}
	return app
}

func round2(x float64) float64 {
	return math.Round(x*100) / 100
}

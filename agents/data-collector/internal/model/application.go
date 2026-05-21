// Package model описывает доменную модель кредитной заявки,
// общую для всех Go-агентов цепочки скоринга.
package model

// Client — анкета клиента, поступающая на вход системы.
type Client struct {
	ID                 string  `json:"id"`
	FullName           string  `json:"full_name"`
	Age                int     `json:"age"`
	MonthlyIncome      float64 `json:"monthly_income"`
	MonthlyExpenses    float64 `json:"monthly_expenses"`
	ExistingDebts      float64 `json:"existing_debts"`
	EmploymentYears    int     `json:"employment_years"`
	CreditHistoryScore int     `json:"credit_history_score"`
}

// Request — параметры запрашиваемого кредита.
type Request struct {
	Amount     float64 `json:"amount"`
	TermMonths int     `json:"term_months"`
	Purpose    string  `json:"purpose"`
}

// Enrichment — обогащение справочными данными,
// заполняется data-collector.
type Enrichment struct {
	Blacklisted bool    `json:"blacklisted"`
	RegionRisk  float64 `json:"region_risk"`
}

// IncomeAnalysis — результат income-analyzer.
type IncomeAnalysis struct {
	PTI             float64 `json:"pti"`
	DTI             float64 `json:"dti"`
	IncomeStability string  `json:"income_stability"`
}

// Risk — оценка risk-evaluator.
type Risk struct {
	Score       float64  `json:"score"`
	EvaluatorID string   `json:"evaluator_id"`
	Factors     []string `json:"factors"`
}

// Decision — итоговое решение decision-maker.
type Decision struct {
	Outcome        string   `json:"outcome"` // approved | rejected | manual_review
	ApprovedAmount float64  `json:"approved_amount"`
	InterestRate   float64  `json:"interest_rate"`
	Reasons        []string `json:"reasons"`
}

// Application — единая заявка, передаваемая по цепочке агентов.
// Каждый агент дополняет своё поле и публикует следующему.
type Application struct {
	TraceID        string         `json:"trace_id"`
	TaskID         string         `json:"task_id"`
	Client         Client         `json:"client"`
	Request        Request        `json:"request"`
	Enrichment     Enrichment     `json:"enrichment"`
	IncomeAnalysis IncomeAnalysis `json:"income_analysis"`
	Risk           Risk           `json:"risk"`
	Decision       Decision       `json:"decision"`
	Explanation    string         `json:"explanation"`
}

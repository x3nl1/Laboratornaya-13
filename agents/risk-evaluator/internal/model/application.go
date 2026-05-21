// Package model — общая доменная модель кредитной заявки.
package model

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

type Request struct {
	Amount     float64 `json:"amount"`
	TermMonths int     `json:"term_months"`
	Purpose    string  `json:"purpose"`
}

type Enrichment struct {
	Blacklisted bool    `json:"blacklisted"`
	RegionRisk  float64 `json:"region_risk"`
}

type IncomeAnalysis struct {
	PTI             float64 `json:"pti"`
	DTI             float64 `json:"dti"`
	IncomeStability string  `json:"income_stability"`
}

type Risk struct {
	Score       float64  `json:"score"`
	EvaluatorID string   `json:"evaluator_id"`
	Factors     []string `json:"factors"`
}

type Decision struct {
	Outcome        string   `json:"outcome"`
	ApprovedAmount float64  `json:"approved_amount"`
	InterestRate   float64  `json:"interest_rate"`
	Reasons        []string `json:"reasons"`
}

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

// Bid — ставка агента на аукционе.
// Меньшее score = лучшая ставка (cost-сильнее, нагрузка-меньше, skill-выше).
type Bid struct {
	TaskID      string  `json:"task_id"`
	EvaluatorID string  `json:"evaluator_id"`
	Cost        float64 `json:"cost"`
	Skill       float64 `json:"skill"`
	Load        int     `json:"load"`
	Available   bool    `json:"available"`
}

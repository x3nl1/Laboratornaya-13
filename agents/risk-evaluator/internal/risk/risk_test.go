package risk

import (
	"testing"

	"github.com/sagapov/lab13/risk-evaluator/internal/model"
)

func goodApp() model.Application {
	return model.Application{
		Client: model.Client{
			MonthlyIncome:      85000,
			ExistingDebts:      0,
			EmploymentYears:    5,
			CreditHistoryScore: 720,
		},
		Enrichment: model.Enrichment{Blacklisted: false, RegionRisk: 0.10},
		IncomeAnalysis: model.IncomeAnalysis{
			PTI:             0.18,
			DTI:             0.18,
			IncomeStability: "stable",
		},
	}
}

func TestScore_GoodClientLow(t *testing.T) {
	score, factors := Score(goodApp())
	if score >= 0.3 {
		t.Fatalf("good client should have low score, got %v", score)
	}
	hasFactor := func(name string) bool {
		for _, f := range factors {
			if f == name {
				return true
			}
		}
		return false
	}
	if !hasFactor("good_history") {
		t.Fatalf("expected good_history factor, got %v", factors)
	}
}

func TestScore_BlacklistDominates(t *testing.T) {
	app := goodApp()
	app.Enrichment.Blacklisted = true
	score, factors := Score(app)
	if score < 0.5 {
		t.Fatalf("blacklisted client must have high score, got %v", score)
	}
	if factors[0] != "blacklisted" {
		t.Fatalf("blacklisted should be first factor, got %v", factors)
	}
}

func TestScore_HighDTIPenalised(t *testing.T) {
	app := goodApp()
	app.IncomeAnalysis.DTI = 0.85
	app.IncomeAnalysis.PTI = 0.45
	score, factors := Score(app)
	// Без штрафов good-клиент даёт ~0.0; +0.15 за high_pti +0.20 за high_dti
	// минус 0.10 за good_history и 0.05 за stable + 0.05 region = ~0.25.
	if score < 0.20 {
		t.Fatalf("high DTI/PTI should bump score, got %v", score)
	}
	hasFactor := func(name string) bool {
		for _, f := range factors {
			if f == name {
				return true
			}
		}
		return false
	}
	if !hasFactor("high_pti") || !hasFactor("high_dti") {
		t.Fatalf("expected high_pti and high_dti factors, got %v", factors)
	}
}

func TestScore_ClampedToOne(t *testing.T) {
	app := model.Application{
		Enrichment:     model.Enrichment{Blacklisted: true, RegionRisk: 0.9},
		IncomeAnalysis: model.IncomeAnalysis{PTI: 0.9, DTI: 0.95, IncomeStability: "risky"},
		Client:         model.Client{CreditHistoryScore: 400},
	}
	score, _ := Score(app)
	if score != 1.0 {
		t.Fatalf("expected clamped to 1.0, got %v", score)
	}
}

func TestApply_StoresEvaluatorID(t *testing.T) {
	out := Apply(goodApp(), "risk-7")
	if out.Risk.EvaluatorID != "risk-7" {
		t.Fatalf("evaluator id not stored: %v", out.Risk.EvaluatorID)
	}
}

func TestMakeBid_LoadAffectsCost(t *testing.T) {
	b1 := MakeBid("t-1", "r-1", 1.0, 0)
	b2 := MakeBid("t-1", "r-1", 1.0, 5)
	if b2.Cost <= b1.Cost {
		t.Fatalf("higher load should make cost higher, got %v vs %v", b1.Cost, b2.Cost)
	}
}

func TestMakeBid_OverloadedNotAvailable(t *testing.T) {
	b := MakeBid("t-1", "r-1", 1.0, 11)
	if b.Available {
		t.Fatalf("overloaded agent must be unavailable")
	}
}

func TestSelectBid_PicksLowestCost(t *testing.T) {
	bids := []model.Bid{
		{EvaluatorID: "r-1", Cost: 1.5, Skill: 0.7, Available: true},
		{EvaluatorID: "r-2", Cost: 1.0, Skill: 0.8, Available: true},
		{EvaluatorID: "r-3", Cost: 0.9, Skill: 0.9, Available: false}, // hors-jeu
	}
	winner, ok := SelectBid(bids)
	if !ok {
		t.Fatal("expected winner")
	}
	if winner.EvaluatorID != "r-2" {
		t.Fatalf("expected r-2 (lowest available cost), got %v", winner.EvaluatorID)
	}
}

func TestSelectBid_TiebreakBySkill(t *testing.T) {
	bids := []model.Bid{
		{EvaluatorID: "r-1", Cost: 1.0, Skill: 0.7, Available: true},
		{EvaluatorID: "r-2", Cost: 1.0, Skill: 0.9, Available: true},
	}
	winner, _ := SelectBid(bids)
	if winner.EvaluatorID != "r-2" {
		t.Fatalf("tiebreak by skill failed: got %v", winner.EvaluatorID)
	}
}

func TestSelectBid_NoAvailable(t *testing.T) {
	bids := []model.Bid{
		{EvaluatorID: "r-1", Cost: 1.0, Skill: 0.7, Available: false},
	}
	if _, ok := SelectBid(bids); ok {
		t.Fatal("must return ok=false when nobody available")
	}
}

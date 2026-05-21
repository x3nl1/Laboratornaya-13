package decision

import (
	"testing"

	"github.com/sagapov/lab13/decision-maker/internal/model"
)

func appWith(score float64, blacklisted bool) model.Application {
	return model.Application{
		Request: model.Request{Amount: 500_000, TermMonths: 24, Purpose: "consumer"},
		Enrichment: model.Enrichment{Blacklisted: blacklisted},
		Risk:       model.Risk{Score: score},
	}
}

func TestMake_Outcomes(t *testing.T) {
	tests := []struct {
		name        string
		score       float64
		blacklisted bool
		want        string
	}{
		{"low risk approved", 0.10, false, OutcomeApproved},
		{"medium risk reduced approved", 0.40, false, OutcomeApproved},
		{"manual review band", 0.60, false, OutcomeManualReview},
		{"high risk rejected", 0.80, false, OutcomeRejected},
		{"blacklisted is rejected even on low score", 0.10, true, OutcomeRejected},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := Make(appWith(tc.score, tc.blacklisted))
			if d.Outcome != tc.want {
				t.Fatalf("got outcome=%q, want %q (score=%v, bl=%v)",
					d.Outcome, tc.want, tc.score, tc.blacklisted)
			}
		})
	}
}

func TestMake_LowRiskFullAmount(t *testing.T) {
	d := Make(appWith(0.10, false))
	if d.ApprovedAmount != 500_000 {
		t.Fatalf("low risk should get full amount, got %v", d.ApprovedAmount)
	}
	if d.InterestRate <= 0 {
		t.Fatalf("interest rate should be positive, got %v", d.InterestRate)
	}
}

func TestMake_MediumRiskReduced(t *testing.T) {
	d := Make(appWith(0.40, false))
	if d.ApprovedAmount >= 500_000 {
		t.Fatalf("medium risk must reduce amount, got %v", d.ApprovedAmount)
	}
	if d.ApprovedAmount <= 0 {
		t.Fatalf("approved amount must remain positive, got %v", d.ApprovedAmount)
	}
}

func TestMake_RateGrowsWithRisk(t *testing.T) {
	low := Make(appWith(0.10, false))
	high := Make(appWith(0.45, false))
	if !(high.InterestRate > low.InterestRate) {
		t.Fatalf("rate should grow with risk: low=%v high=%v",
			low.InterestRate, high.InterestRate)
	}
}

func TestMake_RejectReasonsContainBlacklist(t *testing.T) {
	d := Make(appWith(0.10, true))
	if d.Outcome != OutcomeRejected {
		t.Fatalf("expected rejected")
	}
	found := false
	for _, r := range d.Reasons {
		if r == "blacklisted" {
			found = true
		}
	}
	if !found {
		t.Fatalf("reasons should mention blacklisted, got %v", d.Reasons)
	}
}

func TestApply_StoresDecision(t *testing.T) {
	out := Apply(appWith(0.10, false))
	if out.Decision.Outcome == "" {
		t.Fatalf("decision must be filled")
	}
}

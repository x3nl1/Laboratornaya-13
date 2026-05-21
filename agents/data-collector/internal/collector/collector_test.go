package collector

import (
	"errors"
	"testing"

	"github.com/sagapov/lab13/data-collector/internal/model"
)

func validApp() model.Application {
	return model.Application{
		TaskID:  "t-1",
		TraceID: "tr-1",
		Client: model.Client{
			ID:                 "C-100500",
			FullName:           "Ivan Ivanov",
			Age:                34,
			MonthlyIncome:      85000,
			MonthlyExpenses:    35000,
			ExistingDebts:      12000,
			EmploymentYears:    5,
			CreditHistoryScore: 720,
		},
		Request: model.Request{
			Amount:     500000,
			TermMonths: 24,
			Purpose:    "consumer",
		},
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*model.Application)
		wantErr bool
	}{
		{"valid", func(a *model.Application) {}, false},
		{"empty client id", func(a *model.Application) { a.Client.ID = "" }, true},
		{"whitespace id", func(a *model.Application) { a.Client.ID = "   " }, true},
		{"too young", func(a *model.Application) { a.Client.Age = 17 }, true},
		{"too old", func(a *model.Application) { a.Client.Age = 120 }, true},
		{"zero income", func(a *model.Application) { a.Client.MonthlyIncome = 0 }, true},
		{"negative income", func(a *model.Application) { a.Client.MonthlyIncome = -1 }, true},
		{"zero amount", func(a *model.Application) { a.Request.Amount = 0 }, true},
		{"zero term", func(a *model.Application) { a.Request.TermMonths = 0 }, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := validApp()
			tc.mutate(&app)
			err := Validate(app)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr && !errors.Is(err, ErrInvalidApplication) {
				t.Fatalf("want ErrInvalidApplication, got %v", err)
			}
		})
	}
}

func TestEnrich_RegionRiskFromIDHead(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want float64
	}{
		{"A-region", "A-001", 0.10},
		{"B-region", "B-001", 0.15},
		{"C-region", "C-001", 0.20},
		{"D-region", "D-001", 0.30},
		{"unknown region falls back", "Z-001", 0.25},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := validApp()
			app.Client.ID = tc.id
			out := Enrich(app)
			if out.Enrichment.RegionRisk != tc.want {
				t.Fatalf("region risk: got %v, want %v",
					out.Enrichment.RegionRisk, tc.want)
			}
		})
	}
}

func TestEnrich_Blacklist(t *testing.T) {
	app := validApp()
	app.Client.ID = "C-666"
	out := Enrich(app)
	if !out.Enrichment.Blacklisted {
		t.Fatalf("expected blacklisted=true for C-666")
	}
}

func TestProcess_RejectsInvalid(t *testing.T) {
	app := validApp()
	app.Client.MonthlyIncome = 0
	if _, err := Process(app); err == nil {
		t.Fatal("expected error for invalid application")
	}
}

func TestProcess_HappyPath(t *testing.T) {
	app := validApp()
	out, err := Process(app)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Enrichment.RegionRisk == 0 {
		t.Fatalf("enrichment must be filled")
	}
}

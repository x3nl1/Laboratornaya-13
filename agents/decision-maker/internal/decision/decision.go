// Package decision принимает финальное решение по заявке на основе
// риска и параметров запроса.
//
// Правила (упрощённо, как у учебного скоринга):
//
//	score < 0.3                                  -> approved
//	0.3 <= score < 0.55, не blacklisted          -> approved (со снижением суммы)
//	0.55 <= score < 0.75                         -> manual_review
//	score >= 0.75 или blacklisted                -> rejected
//
// Базовая ставка 12% годовых; за каждые 0.1 риска добавляем 2 п.п.
package decision

import (
	"math"

	"github.com/sagapov/lab13/decision-maker/internal/model"
)

const (
	OutcomeApproved     = "approved"
	OutcomeRejected     = "rejected"
	OutcomeManualReview = "manual_review"
)

// Make формирует Decision на основе входной заявки.
func Make(app model.Application) model.Decision {
	score := app.Risk.Score
	requested := app.Request.Amount

	switch {
	case app.Enrichment.Blacklisted || score >= 0.75:
		return model.Decision{
			Outcome:        OutcomeRejected,
			ApprovedAmount: 0,
			InterestRate:   0,
			Reasons:        rejectReasons(app),
		}

	case score >= 0.55:
		return model.Decision{
			Outcome:        OutcomeManualReview,
			ApprovedAmount: 0,
			InterestRate:   0,
			Reasons:        []string{"score_in_review_band"},
		}

	case score >= 0.3:
		// Одобряем, но урезаем сумму на 20–40% пропорционально риску.
		cut := 0.2 + (score-0.3)*0.8 // 0.3 -> 0.20, 0.55 -> 0.40
		approved := round2(requested * (1 - cut))
		return model.Decision{
			Outcome:        OutcomeApproved,
			ApprovedAmount: approved,
			InterestRate:   rate(score),
			Reasons:        []string{"approved_with_reduced_limit"},
		}

	default: // score < 0.3
		return model.Decision{
			Outcome:        OutcomeApproved,
			ApprovedAmount: requested,
			InterestRate:   rate(score),
			Reasons:        []string{"low_risk"},
		}
	}
}

// Apply подставляет результат в заявку.
func Apply(app model.Application) model.Application {
	app.Decision = Make(app)
	return app
}

func rate(score float64) float64 {
	const base = 12.0
	r := base + (score/0.1)*2
	return round1(r)
}

func rejectReasons(app model.Application) []string {
	rs := []string{"score_above_reject_threshold"}
	if app.Enrichment.Blacklisted {
		rs = append(rs, "blacklisted")
	}
	if app.IncomeAnalysis.DTI > 0.7 {
		rs = append(rs, "excessive_debt_burden")
	}
	return rs
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }
func round2(x float64) float64 { return math.Round(x*100) / 100 }

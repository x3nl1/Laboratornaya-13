// Package risk реализует скоринговую логику и формирование bid'ов
// для аукциона между экземплярами risk-evaluator.
package risk

import (
	"math"
	"sort"

	"github.com/sagapov/lab13/risk-evaluator/internal/model"
)

// Score возвращает оценку риска в диапазоне [0; 1] и список факторов.
//
// Логика — взвешенная сумма «штрафов» от каждого признака.
// Чем выше score, тем рискованнее заявка.
//
//   - blacklisted сразу даёт +0.6 и устанавливает «пол» 0.7
//     (никакие положительные факторы не должны вытащить чёрный список ниже);
//   - PTI > 0.4 — высокая платёжная нагрузка;
//   - DTI > 0.7 — суммарная долговая нагрузка избыточна;
//   - credit_history < 600 — плохая история;
//   - region_risk учитывается напрямую;
//   - стабильность дохода: stable = -0.05, risky = +0.15.
func Score(app model.Application) (float64, []string) {
	var s float64
	var factors []string
	var blacklistFloor bool

	if app.Enrichment.Blacklisted {
		s += 0.6
		blacklistFloor = true
		factors = append(factors, "blacklisted")
	}

	if app.IncomeAnalysis.PTI > 0.4 {
		s += 0.15
		factors = append(factors, "high_pti")
	} else if app.IncomeAnalysis.PTI < 0.2 {
		s -= 0.05
		factors = append(factors, "low_pti")
	}

	if app.IncomeAnalysis.DTI > 0.7 {
		s += 0.20
		factors = append(factors, "high_dti")
	}

	switch {
	case app.Client.CreditHistoryScore >= 700:
		s -= 0.10
		factors = append(factors, "good_history")
	case app.Client.CreditHistoryScore < 600:
		s += 0.20
		factors = append(factors, "bad_history")
	}

	s += app.Enrichment.RegionRisk * 0.5
	if app.Enrichment.RegionRisk > 0.25 {
		factors = append(factors, "high_region_risk")
	}

	switch app.IncomeAnalysis.IncomeStability {
	case "stable":
		s -= 0.05
	case "risky":
		s += 0.15
		factors = append(factors, "unstable_income")
	}

	// Нормализуем в [0; 1].
	if s < 0 {
		s = 0
	}
	if s > 1 {
		s = 1
	}
	if blacklistFloor && s < 0.7 {
		s = 0.7
	}
	// Дублирование фактора недопустимо.
	factors = uniq(factors)
	return round2(s), factors
}

// Apply подставляет результат скоринга в заявку.
func Apply(app model.Application, evaluatorID string) model.Application {
	score, factors := Score(app)
	app.Risk = model.Risk{
		Score:       score,
		EvaluatorID: evaluatorID,
		Factors:     factors,
	}
	return app
}

// MakeBid формирует ставку агента для аукциона.
//
// cost — «себестоимость» обработки задачи; здесь упрощённо считаем
// её обратно пропорциональной skill и прямо пропорциональной load.
// Оркестратор выбирает агента с минимальным cost.
func MakeBid(taskID, evaluatorID string, skill float64, load int) model.Bid {
	if skill <= 0 {
		skill = 0.01
	}
	cost := round2((1.0 / skill) * (1.0 + float64(load)*0.1))
	return model.Bid{
		TaskID:      taskID,
		EvaluatorID: evaluatorID,
		Cost:        cost,
		Skill:       skill,
		Load:        load,
		Available:   load < 10,
	}
}

// SelectBid выбирает лучшую ставку из нескольких.
// Лучшая = минимальный Cost среди доступных.
// При равенстве Cost — побеждает более высокий Skill.
func SelectBid(bids []model.Bid) (model.Bid, bool) {
	avail := make([]model.Bid, 0, len(bids))
	for _, b := range bids {
		if b.Available {
			avail = append(avail, b)
		}
	}
	if len(avail) == 0 {
		return model.Bid{}, false
	}
	sort.SliceStable(avail, func(i, j int) bool {
		if avail[i].Cost != avail[j].Cost {
			return avail[i].Cost < avail[j].Cost
		}
		return avail[i].Skill > avail[j].Skill
	})
	return avail[0], true
}

func round2(x float64) float64 {
	return math.Round(x*100) / 100
}

func uniq(in []string) []string {
	if len(in) == 0 {
		return in
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

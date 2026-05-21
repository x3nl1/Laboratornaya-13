// Package collector реализует бизнес-логику первого агента в цепочке:
// валидацию входящей заявки и обогащение справочными данными.
package collector

import (
	"errors"
	"strings"

	"github.com/sagapov/lab13/data-collector/internal/model"
)

// ErrInvalidApplication возвращается, если заявка не прошла валидацию.
var ErrInvalidApplication = errors.New("invalid application")

// Blacklist — заглушечный «справочник» нежелательных клиентов.
// В реальной системе сюда лез бы внешний источник.
var Blacklist = map[string]bool{
	"C-666": true,
	"C-13":  true,
}

// regionRiskTable — региональный риск по первому символу ID клиента.
// Это упрощение; в проде сюда подтягивались бы реальные геоданные.
var regionRiskTable = map[byte]float64{
	'A': 0.10,
	'B': 0.15,
	'C': 0.20,
	'D': 0.30,
}

// Validate проверяет минимальный набор инвариантов на заявке.
func Validate(app model.Application) error {
	if strings.TrimSpace(app.Client.ID) == "" {
		return ErrInvalidApplication
	}
	if app.Client.Age < 18 || app.Client.Age > 100 {
		return ErrInvalidApplication
	}
	if app.Client.MonthlyIncome <= 0 {
		return ErrInvalidApplication
	}
	if app.Request.Amount <= 0 || app.Request.TermMonths <= 0 {
		return ErrInvalidApplication
	}
	return nil
}

// Enrich дополняет заявку справочными данными.
// Чистая функция — её удобно проверять в юнит-тестах.
func Enrich(app model.Application) model.Application {
	idHead := byte(0)
	if len(app.Client.ID) > 0 {
		idHead = app.Client.ID[0]
	}
	risk, ok := regionRiskTable[idHead]
	if !ok {
		risk = 0.25
	}
	app.Enrichment = model.Enrichment{
		Blacklisted: Blacklist[app.Client.ID],
		RegionRisk:  risk,
	}
	return app
}

// Process — комбинированный шаг: валидация + обогащение.
// Возвращает обогащённую заявку либо ошибку валидации.
func Process(app model.Application) (model.Application, error) {
	if err := Validate(app); err != nil {
		return app, err
	}
	return Enrich(app), nil
}

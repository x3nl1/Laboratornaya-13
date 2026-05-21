# Протокол сообщений между агентами

Все сообщения — JSON, передаются через NATS.

## Очереди (subjects)

| Subject              | Кто публикует   | Кто подписан        | Назначение                                   |
|----------------------|-----------------|---------------------|----------------------------------------------|
| `scoring.collect`    | orchestrator    | data-collector      | Старт цепочки: новая заявка                  |
| `scoring.income`     | data-collector  | income-analyzer     | Передача обогащённой заявки                  |
| `scoring.risk`       | income-analyzer | risk-evaluator (q)  | Аукцион между экземплярами риск-оценки       |
| `scoring.decision`   | risk-evaluator  | decision-maker      | Подсчитанный риск → формирование решения     |
| `scoring.explain`    | decision-maker  | llm-explainer       | Запрос на LLM-объяснение                     |
| `scoring.completed`  | llm-explainer   | orchestrator        | Финальный результат с объяснением            |
| `auction.bid.req`    | orchestrator    | risk-evaluator (*)  | Запрос «оценщик, какова твоя цена?»          |
| `auction.bid.resp.*` | risk-evaluator  | orchestrator        | Ответ с ценой и характеристиками             |
| `agent.heartbeat`    | все агенты      | dashboard           | Раз в 5 сек, для UI                          |
| `tasks.queue.depth`  | orchestrator    | scaler              | Метрика длины очередей для авто-масштабирования |

`q` = NATS queue group (балансировка), `*` = wildcard subject.

## Структура заявки (`Application`)

```json
{
  "trace_id": "uuid",
  "task_id": "uuid",
  "client": {
    "id": "C-100500",
    "full_name": "Иванов Иван Иванович",
    "age": 34,
    "monthly_income": 85000.0,
    "monthly_expenses": 35000.0,
    "existing_debts": 12000.0,
    "employment_years": 5,
    "credit_history_score": 720
  },
  "request": {
    "amount": 500000.0,
    "term_months": 24,
    "purpose": "consumer"
  },
  "enrichment": {
    "blacklisted": false,
    "region_risk": 0.15
  },
  "income_analysis": {
    "pti": 0.18,
    "dti": 0.55,
    "income_stability": "stable"
  },
  "risk": {
    "score": 0.27,
    "evaluator_id": "risk-1",
    "factors": ["low_pti", "good_history"]
  },
  "decision": {
    "outcome": "approved",
    "approved_amount": 500000.0,
    "interest_rate": 14.5,
    "reasons": ["risk_below_threshold"]
  },
  "explanation": "Решение: одобрено. Клиент..."
}
```

## Bid (аукцион)

```json
{
  "task_id": "uuid",
  "evaluator_id": "risk-2",
  "cost": 0.3,
  "skill": 0.85,
  "load": 4,
  "available": true
}
```

Оркестратор выбирает агента с минимальным `cost / skill * (1 + load*0.1)`.

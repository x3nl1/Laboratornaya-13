# Архитектура — кредитный скоринг (вариант 19)

Распределённая система обработки кредитной заявки. Пользователь
отправляет JSON-заявку в FastAPI оркестратора, тот запускает её
по цепочке агентов через NATS и возвращает финальное решение
с человекочитаемым объяснением.

## Высокоуровневая схема

```mermaid
flowchart LR
    user([Клиент API / Streamlit]) -->|POST /api/score| orch[Orchestrator<br>FastAPI + asyncio]

    subgraph Pipeline
      direction LR
      orch -->|scoring.collect| dc[data-collector<br>Go]
      dc   -->|scoring.income| ia[income-analyzer<br>Go]
      ia   -->|scoring.risk.request| orch
      orch -->|auction.bid.req| re1[risk-evaluator-1<br>Go + Redis]
      orch -->|auction.bid.req| re2[risk-evaluator-2<br>Go + Redis]
      re1  -.->|bid| orch
      re2  -.->|bid| orch
      orch -->|scoring.risk.<id>| re_sel[winner risk-evaluator]
      re_sel -->|scoring.decision| dm[decision-maker<br>Go]
      dm   -->|scoring.explain| llm[llm-explainer<br>Python + LLM]
      llm  -->|scoring.completed| orch
    end

    orch -->|response| user

    re1 <-->|state, cache| redis[(Redis)]
    re2 <-->|state, cache| redis

    orch -.->|OTLP| jaeger[Jaeger]
    dc   -.->|OTLP| jaeger
    ia   -.->|OTLP| jaeger
    re1  -.->|OTLP| jaeger
    dm   -.->|OTLP| jaeger

    scaler[Docker Scaler] -->|spawn replicas| re3[risk-evaluator-N]
    orch --- scaler
```

## Компоненты

### Go-агенты

| Агент             | Subject (in)               | Subject (out)               | Роль                                              |
|-------------------|----------------------------|-----------------------------|---------------------------------------------------|
| `data-collector`  | `scoring.collect`          | `scoring.income`            | Валидация и обогащение заявки (blacklist, регион) |
| `income-analyzer` | `scoring.income`           | `scoring.risk.request`      | Расчёт PTI/DTI, оценка стабильности дохода        |
| `risk-evaluator`  | `auction.bid.req`, `scoring.risk.<id>` | `auction.bid.resp.<task>`, `scoring.decision` | Аукцион, скоринг по правилам, состояние в Redis |
| `decision-maker`  | `scoring.decision`         | `scoring.explain`           | Решение (approved/rejected/manual_review), ставка |

### Python-сервисы

- **`orchestrator`** — FastAPI + nats-py. Управляет pipeline'ом, проводит
  аукцион между risk-evaluator'ами, делает retry с backoff'ом, запускает
  scaler. Эндпоинты: `/api/score`, `/api/agents`, `/api/tasks`,
  `/api/health`.
- **`llm-explainer`** — слушает `scoring.explain`, дёргает LLM (stub
  / DeepSeek / Ollama — выбирается через `LLM_PROVIDER`), пишет ответ
  в `scoring.completed`.
- **`dashboard`** — Streamlit, читает `/api/health`, `/api/agents`,
  `/api/tasks` и умеет запускать `POST /api/score` готовыми сэмплами.

### Инфраструктура

- **NATS 2.10** — брокер сообщений (subjects + queue groups).
- **Redis 7** — состояние risk-evaluator (счётчики обработанных задач,
  кэш скорингов, текущая нагрузка).
- **Jaeger 1.55** — трассировки через OTLP/HTTP. Все агенты и оркестратор
  пропагируют trace-context через JSON-конверт `Envelope.carrier`.
- **Docker Compose** — единый запуск.

## Pipeline на одном задании

```mermaid
sequenceDiagram
    participant U as User (API)
    participant O as Orchestrator
    participant DC as data-collector
    participant IA as income-analyzer
    participant R1 as risk-evaluator-1
    participant R2 as risk-evaluator-2
    participant DM as decision-maker
    participant LL as llm-explainer

    U->>O: POST /api/score
    O->>DC: scoring.collect (envelope)
    DC->>IA: scoring.income
    IA->>O: scoring.risk.request
    O->>R1: auction.bid.req
    O->>R2: auction.bid.req
    R1-->>O: bid (cost=1.1, load=0)
    R2-->>O: bid (cost=1.4, load=2)
    Note over O: select_winner -> R1
    O->>R1: scoring.risk.R1 (envelope)
    R1->>DM: scoring.decision
    DM->>LL: scoring.explain
    LL->>O: scoring.completed
    O-->>U: ScoringResult
```

## Как реализованы 8 заданий

1. **Полная система из 5 агентов на Go + Python.** 4 Go-агента
   (`data-collector`, `income-analyzer`, `risk-evaluator`, `decision-maker`)
   плюс Python-агент `llm-explainer`. Каждый — отдельный микросервис со
   своим `go.mod` / `pyproject.toml` и собственным Dockerfile.
2. **Цепочка задач.** Каждый агент публикует на subject следующего.
   Оркестратор задаёт точку входа (`scoring.collect`) и ждёт
   `scoring.completed`.
3. **Распределённая трассировка.** OpenTelemetry SDK во всех Go-агентах
   и в оркестраторе, экспорт через OTLP/HTTP в Jaeger. Контекст
   пропагируется в `Envelope.carrier` (W3C TraceContext).
4. **Состояние в Redis.** `risk-evaluator` хранит в Redis: счётчик
   обработанных задач, текущую нагрузку, кэш скорингов по `task_id`.
   Restoration: при старте читаем счётчик из Redis.
5. **Динамическое масштабирование.** `DockerScaler` в оркестраторе:
   по heartbeat'ам считает суммарный `in_flight`, через Docker API
   запускает дополнительные контейнеры `risk-evaluator` при превышении
   `SCALE_THRESHOLD`.
6. **Аукцион.** Перед стадией риска оркестратор шлёт `auction.bid.req`,
   все экземпляры risk-evaluator отвечают своими ставками
   (`cost = 1/skill * (1 + load*0.1)`). `select_winner` выбирает
   минимальный cost; ничью разруливает по skill, потом по load.
7. **LLM-агент.** Python-сервис `llm-explainer` поддерживает три
   провайдера: `stub` (детерминированный, для тестов), `deepseek`
   (облачный API), `ollama` (локально). Переключается через
   `LLM_PROVIDER`. Промпт собирается из заполненной заявки.
8. **Веб-интерфейс.** Streamlit-панель показывает живых агентов
   (по heartbeat'ам), задачи в pipeline, форму для ручного запуска
   с готовыми сэмплами и историю этапов.

## Как трогать систему руками

```bash
# 1. Поднять всё
docker compose up --build -d

# 2. Streamlit:           http://localhost:8501
#    FastAPI Swagger:     http://localhost:8000/docs
#    Jaeger UI:           http://localhost:16686

# 3. Или из CLI
curl -X POST http://localhost:8000/api/score \
     -H 'Content-Type: application/json' \
     -d @tests/sample_application.json
```

## Тесты

- **Go.** `go test ./...` в каждом из четырёх агентов. Табличные
  юнит-тесты для скоринга, аукциона, расчёта PTI/DTI, валидации.
- **Python.** `pytest` в `orchestrator/`, `agents/llm-explainer/`,
  `dashboard/`. Покрытие: аукцион, retry, scaler, провайдеры LLM,
  сборка промпта, HTTP-клиент дашборда (через `respx`).

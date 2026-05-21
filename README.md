# Лабораторная работа №13 — Мультиагентные системы

**Студент:** Агапов Степан Александрович  
**Группа:** 221331  
**Вариант:** 19 — Финтех: кредитный скоринг (повышенная сложность)

## Предметная область

Распределённая мультиагентная система кредитного скоринга. Заявка клиента
проходит цепочку из четырёх специализированных агентов: сбор данных →
анализ доходов → оценка риска → формирование решения.

## Состав агентов

| Агент              | Язык   | Роль                                                                |
|--------------------|--------|---------------------------------------------------------------------|
| `data-collector`   | Go     | Принимает и валидирует анкету клиента, обогащает справочными данными |
| `income-analyzer`  | Go     | Считает PTI/DTI, оценивает стабильность доходов                     |
| `risk-evaluator`   | Go     | Скоринг по правилам, состояние в Redis (счётчики, кэш)              |
| `decision-maker`   | Go     | Принимает решение: одобрить / отказать / отправить на ручной разбор |
| `llm-explainer`    | Python | LLM-агент: генерирует человекочитаемое объяснение решения           |
| `orchestrator`     | Python | FastAPI + asyncio + nats-py, цепочка, retry, аукцион, scaler        |
| `dashboard`        | Python | Streamlit-панель: статус агентов, очереди, ручной запуск            |

## Выполненные задания (повышенная сложность, варианты 11–30)

1. ✅ Полная система из 5 агентов на Go + Python (микросервисы через NATS)
2. ✅ Цепочка задач (pipeline): collector → income → risk → decision → LLM
3. ✅ Распределённая трассировка через OpenTelemetry → Jaeger
4. ✅ Агент `risk-evaluator` хранит состояние в Redis (счётчики, кэш скорингов)
5. ✅ Динамическое масштабирование через Docker API (порог по длине очереди)
6. ✅ Аукционное распределение задач между экземплярами `risk-evaluator`
7. ✅ LLM-агент на Python (DeepSeek API / Ollama) — объяснение решения
8. ✅ Веб-интерфейс Streamlit для мониторинга и ручного запуска заявок

## Стек

- **Go 1.22**, `nats.go`, `redis/go-redis`, `otel`
- **Python 3.11**, `nats-py`, `asyncio`, `fastapi`, `streamlit`, `httpx`
- **NATS 2.10**, **Redis 7**, **Jaeger** (OTLP)
- **Docker Compose** для локального оркестрования

## Запуск

```bash
# Поднять инфраструктуру (NATS + Redis + Jaeger)
docker compose up -d nats redis jaeger

# Собрать и запустить агентов
docker compose up --build

# Веб-панель
# Streamlit:  http://localhost:8501
# FastAPI:    http://localhost:8000/docs
# Jaeger UI:  http://localhost:16686
```

## Запуск тестов

```bash
# Go-тесты
cd agents/data-collector && go test ./...
cd ../income-analyzer    && go test ./...
cd ../risk-evaluator     && go test ./...
cd ../decision-maker     && go test ./...

# Python-тесты
cd orchestrator && pytest
cd ../llm-agent && pytest
```

## Структура

```
.
├── docker-compose.yml
├── README.md
├── PROMPT_LOG.md
├── docs/
│   ├── architecture.md         # описание архитектуры
│   └── pipeline.puml           # диаграмма цепочки
├── agents/
│   ├── data-collector/         # Go
│   ├── income-analyzer/        # Go
│   ├── risk-evaluator/         # Go (Redis state)
│   ├── decision-maker/         # Go
│   └── llm-explainer/          # Python (Ollama / DeepSeek)
├── orchestrator/               # FastAPI + asyncio + nats-py
├── dashboard/                  # Streamlit
└── shared/
    └── proto/                  # JSON-схемы сообщений
```

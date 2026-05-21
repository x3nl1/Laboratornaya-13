# Prompt Log

Лабораторная работа №13 — Мультиагентные системы.
Вариант **19 (Финтех: кредитный скоринг)**, повышенная сложность,
все 8 заданий из второго блока.

Студент: Агапов Степан Александрович, группа 221331.

Использовался Claude Opus 4.7 через Kiro IDE как основной инструмент,
часть промптов прогоняли через DeepSeek для перепроверки решений
по части бизнес-логики (формулы PTI/DTI, аннуитет).

---

## Подготовка проекта

### Промпт 1
**Инструмент:** Claude (Kiro IDE)  
**Промпт:** «Прочитай методичку лаб. работы №13, посмотри вариант 19
(Финтех: кредитный скоринг). Спроектируй структуру репозитория для
повышенной сложности: 4 Go-агента, Python-оркестратор, LLM-агент,
Streamlit-дашборд, NATS + Redis + Jaeger в Docker Compose. Сначала
сделай `.gitignore` и `README.md`.»  
**Результат:** Получил план: `agents/{data-collector, income-analyzer,
risk-evaluator, decision-maker, llm-explainer}`, `orchestrator/`,
`dashboard/`, `shared/proto/`, `docs/`. Создан `.gitignore` со всеми
артефактами (бинарники, venv, target, __pycache__, .env), и `README.md`
с разделом «Выполненные задания».  
**Что правил вручную:** добавил ФИО и группу в README после первого
прохода.  
**Время:** ~10 минут.

### Промпт 2
**Инструмент:** Claude  
**Промпт:** «Опиши протокол сообщений между агентами в shared/proto.
Какие subject'ы, какие JSON-структуры, как передаём trace context.»  
**Результат:** Появился `shared/proto/messages.md` с таблицей
subject'ов (collect → income → risk-request → risk.<id> → decision →
explain → completed) и описанием `Application`, `Bid`, `Envelope`.
Решение пропагировать OTEL-context через `Envelope.carrier` (вместо
NATS-headers) — единый формат для Go и Python.  
**Что правил вручную:** добавил wildcard-комментарий про
`auction.bid.resp.*`.  
**Время:** ~7 минут.

### Промпт 3
**Инструмент:** Claude  
**Промпт:** «Сделай `docker-compose.yml` с NATS 2.10 (-js -m 8222),
Redis 7, Jaeger all-in-one с OTLP, и сервисы для всех агентов и
оркестратора. Risk-evaluator с replicas: 2.»  
**Результат:** Получил compose с сетью `scoring-net`, проброшенными
портами для UI (16686 Jaeger, 8501 Streamlit, 8000 FastAPI),
`/var/run/docker.sock` примонтирован в оркестратор для scaler'а.  
**Что правил вручную:** добавил `OLLAMA_URL=host.docker.internal`
для случая локального LLM на хосте.  
**Время:** ~5 минут.

---

## Задание 1. Полная система из 3–5 агентов на Go

### Промпт 1
**Инструмент:** Claude  
**Промпт:** «Реализуй data-collector на Go: пакет model для
Application/Client/Request/Risk/Decision; пакет collector с Validate
и Enrich (blacklist + region risk по первому символу ID); main.go
подписывается на scoring.collect, публикует в scoring.income.
Пиши с slog, NATS-reconnect, heartbeat'ом раз в 5 секунд.»  
**Результат:** Сгенерировал структуру `internal/{model,collector,
tracing}` + main.go. Сразу с конвертом `envelope` для пропагации
trace context (`carrier: propagation.MapCarrier`).  
**Что правил вручную:** изначально модель содержала только обогащение,
добавил все доменные поля (income_analysis, risk, decision) — нужно
для следующих агентов в цепочке.  
**Время:** ~12 минут.

### Промпт 2
**Инструмент:** Claude  
**Промпт:** «Напиши table-driven тесты для collector: Validate
(пустой ID, возраст вне 18..100, отрицательный доход, нулевой term),
Enrich (region risk по первой букве, blacklist). Используй
errors.Is для проверки sentinel-ошибки.»  
**Результат:** 17 тестов зелёные с первого запуска. Особенно понравилось,
что `errors.Is(err, ErrInvalidApplication)` явно проверяет тип ошибки.  
**Что правил вручную:** ничего.  
**Время:** ~7 минут.

### Промпт 3
**Инструмент:** Claude  
**Промпт:** «По шаблону data-collector сделай income-analyzer:
формула аннуитета, PTI = payment / income, DTI = (existing + payment) / income,
StabilityByEmployment (5+ stable, 2+ moderate, иначе risky).»  
**Результат:** Получил рабочий пакет income с тестами. Эталонный
платёж 500000 / 24 / 15% годовых посчитал из головы (24238) — тест
упал, реальное значение 24243.32. Поправил eps в тесте.  
**Что правил вручную:** скорректировал ожидаемый платёж после первого
прогона тестов.  
**Время:** ~10 минут.

### Промпт 4
**Инструмент:** Claude  
**Промпт:** «Сделай decision-maker. Правила: score < 0.3 → approved
полная сумма; 0.3 ≤ score < 0.55 → approved с урезанием суммы на
20–40% пропорционально риску; 0.55 ≤ score < 0.75 → manual_review;
≥ 0.75 или blacklisted → rejected. Ставка 12% базовая, +2 п.п.
за каждые 0.1 риска.»  
**Результат:** Чистая функция `Make(app) Decision` + table-driven
тест на все 5 исходов. Все 6 тестов зелёные сразу.  
**Что правил вручную:** ничего.  
**Время:** ~8 минут.

### Итого
- **Промптов:** 4
- **Что правил вручную:** эталон аннуитета в одном тесте (real value
  оказался на 5 рублей выше), доменные поля в model.Application добавил
  заранее
- **Время:** ~37 минут

---

## Задание 2. Цепочка задач (pipeline)

### Промпт 1
**Инструмент:** Claude  
**Промпт:** «В оркестраторе нужен pipeline-движок на asyncio.
submit(application) — публикует в scoring.collect, ждёт
scoring.completed по своему task_id, возвращает результат с
elapsed_ms и историей этапов. Нужно ловить scoring.failed и
устанавливать exception в future.»  
**Результат:** `app/pipeline.py` с `Pipeline` и `PendingTask`,
`asyncio.Future` под каждый task_id, подписки на completed/failed.
History как list[dict] для дашборда.  
**Что правил вручную:** изначально pipeline ждал только
scoring.completed; добавил отдельную ветку `_run_auction_when_ready`,
который перехватывает результат income-analyzer (sub
`scoring.risk.request`), проводит аукцион и шлёт победителю.  
**Время:** ~15 минут.

### Промпт 2
**Инструмент:** Claude  
**Промпт:** «У nats-py подписка возвращает Subscription. Как сделать
одноразовую подписку с timeout? Чтобы получить ровно одно сообщение
после публикации scoring.risk.request от income-analyzer.»  
**Результат:** Решение через `asyncio.Future` + `subscribe(cb=...)` +
`unsubscribe()` после первого сообщения. Альтернативно можно request-reply,
но тут нужно перехватить сообщение в обычной очереди — поэтому ручная
обвязка.  
**Что правил вручную:** добавил re-publish если task_id не наш
(если две заявки идут одновременно).  
**Время:** ~10 минут.

### Итого
- **Промптов:** 2
- **Что правил вручную:** обработка одновременных заявок (re-publish
  чужого сообщения)
- **Время:** ~25 минут

---

## Задание 3. Распределённая трассировка (Jaeger)

### Промпт 1
**Инструмент:** Claude  
**Промпт:** «OpenTelemetry через OTLP HTTP в Jaeger в Go. Setup
TracerProvider с BatchSpanProcessor, ресурс с service.name,
семантические конвенции v1.24, AlwaysSample. Что вернуть как
shutdown функцию.»  
**Результат:** Пакет `internal/tracing` — настройка через
`otlptracehttp.New` с `WithEndpointURL(endpoint+"/v1/traces")` и
`WithInsecure`. Возвращаем `tp.Shutdown` для graceful shutdown.  
**Что правил вручную:** не валим агента если init трассировки
упал — это опционально, мы и без Jaeger должны работать.  
**Время:** ~8 минут.

### Промпт 2
**Инструмент:** Claude  
**Промпт:** «Как пропагировать trace-context через NATS, если
сообщения идут как JSON?»  
**Результат:** Решение — `propagation.MapCarrier` (это просто
`map[string]string`), `prop.Inject(ctx, carrier)` на отправителе,
`prop.Extract(ctx, carrier)` на получателе. Запихнул в
`Envelope.carrier`. Для Python — `opentelemetry.propagate.inject`.  
**Что правил вручную:** скопировал tracing.go в каждый Go-агент
(в Go нельзя просто шарить пакет между разными модулями без replace).
Можно было сделать workspace, но решил оставить независимые модули
для простоты.  
**Время:** ~12 минут.

### Промпт 3
**Инструмент:** Claude  
**Промпт:** «В Python оркестраторе подключи OTEL: TracerProvider,
OTLPSpanExporter (HTTP), BatchSpanProcessor; FastAPIInstrumentor
для авто-инструментации запросов; в pipeline.submit — span с
task.id и client.id.»  
**Результат:** `app/tracing.py` + `FastAPIInstrumentor().instrument_app(app)`
в main. В pipeline `tracer.start_as_current_span("pipeline.submit")`
с атрибутами.  
**Что правил вручную:** обернул init в try/except с warning'ом —
если Jaeger недоступен, не падать.  
**Время:** ~10 минут.

### Итого
- **Промптов:** 3
- **Что правил вручную:** копировал tracing.go между агентами вручную
  (вместо go workspace)
- **Время:** ~30 минут

---

## Задание 4. Агент с состоянием (Redis)

### Промпт 1
**Инструмент:** Claude  
**Промпт:** «risk-evaluator должен хранить в Redis: счётчик обработанных
задач, текущую нагрузку (для аукциона), кэш скорингов по task_id (TTL 24ч).
Сделай интерфейс Store, реальную RedisStore поверх go-redis/v9 и
mem-store для тестов.»  
**Результат:** `internal/state/state.go` с `Store interface`,
`RedisStore` (Incr/Get/Set с TTL для load и cache), и в
`state_test.go` — `memStore` который реализует тот же интерфейс,
проверяется через `var _ Store = (*memStore)(nil)`.  
**Что правил вручную:** ничего.  
**Время:** ~13 минут.

### Промпт 2
**Инструмент:** Claude  
**Промпт:** «В main risk-evaluator: при старте Ping Redis, если
доступен — читаем processed counter и логируем "restored state
from redis". При перезапуске счётчик не должен сбрасываться.
Обработка задач атомарно увеличивает Redis.»  
**Результат:** Добавил `store.Ping(ctx)` в startup, `IncProcessed`
в обработчике задачи, кэш-lookup перед вычислением (если score
уже считался — берём из кэша).  
**Что правил вручную:** добавил `factors: ["from_cache"]` чтобы
видеть в логах cache hit.  
**Время:** ~9 минут.

### Промпт 3
**Инструмент:** Claude  
**Промпт:** «Тесты для memStore: монотонность инкремента, round-trip
load, cache miss/hit, конкурентный инкремент через 100 горутин.»  
**Результат:** 4 теста, включая `TestMemStore_ConcurrentInc` с
`sync.WaitGroup` и проверкой что счётчик равен N.  
**Что правил вручную:** ничего.  
**Время:** ~7 минут.

### Итого
- **Промптов:** 3
- **Что правил вручную:** добавил marker "from_cache" в factors
  для отладки
- **Время:** ~29 минут

---

## Задание 5. Динамическое масштабирование

### Промпт 1
**Инструмент:** Claude  
**Промпт:** «В оркестраторе сделай DockerScaler: смотрит на
heartbeat'ы агентов (HeartbeatRegistry с TTL), считает суммарный
in_flight, если > порога — стартует через docker-py дополнительные
контейнеры risk-evaluator, до max_replicas.»  
**Результат:** `app/scaler.py` с `HeartbeatRegistry`, `DockerScaler`,
методом `desired_replicas(in_flight, current)` (чистая функция,
тестируется без Docker), `tick()` для периодического запуска и
`run(stop)` для фонового цикла.  
**Что правил вручную:** Docker SDK не везде доступен (например,
в тестах) — обернул `import docker` в try/except, и сделал no-op
если клиента нет. Это позволяет тестам не требовать Docker.  
**Время:** ~14 минут.

### Промпт 2
**Инструмент:** Claude  
**Промпт:** «Тесты для scaler: registry update/expire,
desired_replicas в трёх режимах (ниже порога, выше, capped максимумом),
threshold=0 не должен уронить деление на ноль.»  
**Результат:** 6 тестов, все зелёные. Особенно полезный был
`test_threshold_zero_does_not_divide_by_zero` — ловит регрессию.  
**Что правил вручную:** ничего.  
**Время:** ~6 минут.

### Промпт 3
**Инструмент:** Claude  
**Промпт:** «В FastAPI lifespan создай scaler_task через
asyncio.create_task, останавливай через asyncio.Event при shutdown.»  
**Результат:** В `app/main.py` — `state.scaler_stop = asyncio.Event()`,
запуск в lifespan, ожидание `await asyncio.wait_for(scaler_task, 2.0)`
при выходе.  
**Что правил вручную:** ничего.  
**Время:** ~5 минут.

### Итого
- **Промптов:** 3
- **Что правил вручную:** опциональный импорт docker (no-op при отсутствии)
- **Время:** ~25 минут

---

## Задание 6. Аукционное распределение задач

### Промпт 1
**Инструмент:** Claude  
**Промпт:** «Аукцион: оркестратор шлёт auction.bid.req с task_id;
все экземпляры risk-evaluator подписаны на этот subject и отвечают
на auction.bid.resp.<task_id> своей ставкой (cost, skill, load,
available). Cost = (1/skill) * (1 + load*0.1). Оркестратор слушает
ответы N миллисекунд (auction_timeout_sec) и выбирает минимальный
cost. Победитель получает задачу на свой персональный subject
scoring.risk.<agent_id>.»  
**Результат:** В Go-стороне `MakeBid` (чистая функция) и `SelectBid`
(тестируемая). В Python — функция `select_winner` отдельно от
NATS-кода. Сбор bids — через subscribe + sleep + unsubscribe.  
**Что правил вручную:** изначально tiebreak был только по skill,
добавил вторичный по load (меньше — лучше).  
**Время:** ~15 минут.

### Промпт 2
**Инструмент:** Claude  
**Промпт:** «Тесты select_winner: pick lowest, skip unavailable,
tiebreak by skill, parametrize по cost-arrays, empty list → None.»  
**Результат:** 8 тестов в Python, 4 в Go (на стороне risk-evaluator
тестируем `MakeBid` и `SelectBid`). Все зелёные.  
**Что правил вручную:** ничего.  
**Время:** ~7 минут.

### Итого
- **Промптов:** 2
- **Что правил вручную:** добавил load во tiebreak
- **Время:** ~22 минуты

---

## Задание 7. Интеграция LLM-агента

### Промпт 1
**Инструмент:** Claude  
**Промпт:** «llm-explainer: Python-агент, провайдеры stub
(детерминированный), DeepSeek (OpenAI-совместимый POST на
api.deepseek.com/chat/completions), Ollama (локальный
http://host:11434/api/generate). Выбор через LLM_PROVIDER env.
Если deepseek но ключа нет — fallback на stub с warning'ом.»  
**Результат:** `app/providers.py` с `Provider` Protocol и тремя
реализациями. Функция `from_env()` инкапсулирует логику выбора.  
**Что правил вручную:** добавил `httpx.Timeout` для DeepSeek
(60 сек) и Ollama (60 сек) — без таймаута зависает.  
**Время:** ~12 минут.

### Промпт 2
**Инструмент:** Claude  
**Промпт:** «build_prompt(application) собирает промпт из заявки:
ФИО/возраст/доход/долги/PTI/DTI/стабильность/score/факторы/решение.
В конце инструкция «Объясни простым языком 3–5 предложений».»  
**Результат:** Чистая функция, тестируется без сети. 2 теста: на
наличие ключевых полей и на пустой список факторов.  
**Что правил вручную:** изначально добавил тест что в промпте нет
слова «одобрено» (хотел проверить английский outcome=approved) —
но в инструкции для LLM как раз написано «решение клиенту»,
содержит формы слова «одобрить». Тест упал, убрал лишнюю проверку.  
**Время:** ~9 минут.

### Промпт 3
**Инструмент:** Claude  
**Промпт:** «Тесты run_once: FakeProvider возвращает фикстурный текст,
проверяем что он попал в Application.explanation; FailingProvider
кидает RuntimeError — должна попасть в explanation fallback-фраза.»  
**Результат:** 2 теста зелёные. Агент не падает на ошибке провайдера.  
**Что правил вручную:** ничего.  
**Время:** ~5 минут.

### Итого
- **Промптов:** 3
- **Что правил вручную:** убрал глупую проверку про слово «одобрено»
  из теста промпта
- **Время:** ~26 минут

---

## Задание 8. Веб-интерфейс мониторинга

### Промпт 1
**Инструмент:** Claude  
**Промпт:** «Streamlit-дашборд для оркестратора. Сверху три метрики
(статус, агентов алive, задач). Таблица агентов из /api/agents.
Список текущих задач в expander'ах. Форма с готовыми сэмплами
(хороший / пограничный / рисковый клиент), JSON-редактор,
кнопка POST /api/score. Результат с decision-outcome,
elapsed_ms, JSON-application и таблицей history.»  
**Результат:** `dashboard/app.py` + helper `dash/client.py` для
HTTP, `dash/samples.py` с 3 готовыми клиентами. История этапов
рендерится как DataFrame с timestamp'ами.  
**Что правил вручную:** добавил try/except вокруг каждого вызова
оркестратора (`_safe_call`) — без этого UI красным горит при
любом таймауте.  
**Время:** ~14 минут.

### Промпт 2
**Инструмент:** Claude  
**Промпт:** «Тесты для dash/client.py: моки на httpx через respx,
проверяем что score/health/agents/tasks вызывают правильные
endpoint'ы и парсят json. Тесты для samples — все три имеют
обязательные поля, рисковый клиент действительно более рисковый.»  
**Результат:** 8 тестов через `respx.mock`. Все зелёные.  
**Что правил вручную:** в `pyproject.toml` пришлось добавить
`respx>=0.21.0` в `[project.optional-dependencies].dev` —
сначала забыл.  
**Время:** ~8 минут.

### Итого
- **Промптов:** 2
- **Что правил вручную:** добавил respx в зависимости, обернул API
  вызовы в _safe_call для UX
- **Время:** ~22 минуты

---

## Сводка

| Раздел                   | Промптов | Время    |
|--------------------------|----------|----------|
| Подготовка проекта       | 3        | ~22 мин  |
| Задание 1 — 5 агентов Go | 4        | ~37 мин  |
| Задание 2 — pipeline     | 2        | ~25 мин  |
| Задание 3 — Jaeger       | 3        | ~30 мин  |
| Задание 4 — Redis state  | 3        | ~29 мин  |
| Задание 5 — scaler       | 3        | ~25 мин  |
| Задание 6 — аукцион      | 2        | ~22 мин  |
| Задание 7 — LLM          | 3        | ~26 мин  |
| Задание 8 — UI           | 2        | ~22 мин  |
| **Итого**                | **25**   | **~4ч**  |

**Что показал процесс:**
- Большинство тестов зелёные с первого прогона — table-driven
  стиль и чистые функции хорошо ложатся на AI-разработку.
- Ошибся в одном эталоне (аннуитет посчитал на 5 ₽ ниже) и
  в одном тесте (про слово «одобрено» в промпте) — поймали тесты,
  не прод.
- Главное ручное вмешательство — структурные решения: Envelope
  с carrier, no-op Docker scaler в тестах, fallback провайдеров
  LLM, обработка одновременных заявок в pipeline.
- Дублирование кода между Go-модулями (`tracing.go`, `model/application.go`)
  — сознательное упрощение вместо go workspace; для учебной
  работы 5 агентов это нормально.

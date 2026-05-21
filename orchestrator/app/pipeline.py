"""Движок цепочки кредитного скоринга.

Запускает заявку через 5 этапов:
    1. data-collector       (collect)
    2. income-analyzer      (income)
    3. risk-evaluator       (auction + risk)
    4. decision-maker       (decision)
    5. llm-explainer        (explain)

Реализует:
  - таймаут на каждый этап,
  - retry при сбое,
  - сбор bid'ов аукциона,
  - таймстемпы для измерения латентности,
  - распределённую трассировку (контекст пропагируется в Envelope.carrier).
"""

from __future__ import annotations

import asyncio
import json
import logging
import time
import uuid
from dataclasses import dataclass, field
from typing import Any, Dict, List, Optional

from nats.aio.client import Client as NATS
from opentelemetry import trace
from opentelemetry.propagate import inject

from app.auction import select_winner
from app.config import settings
from app.models import Application, Bid, Envelope, ScoringResult
from app.retry import RetryError, retry_async

log = logging.getLogger(__name__)


@dataclass
class PendingTask:
    """Состояние выполняемой задачи: futures для каждого этапа."""

    task_id: str
    started_at: float
    history: List[Dict[str, Any]] = field(default_factory=list)
    final_future: asyncio.Future[Application] = field(default=None)  # type: ignore[assignment]


class Pipeline:
    """Связывает API-запрос со сменой состояний в цепочке агентов."""

    def __init__(self, nc: NATS) -> None:
        self.nc = nc
        self.tasks: Dict[str, PendingTask] = {}

    # ---- инициализация подписок ----

    async def setup_subscriptions(self) -> None:
        """Подписки на финальные/промежуточные сообщения цепочки."""
        await self.nc.subscribe("scoring.completed", cb=self._on_completed)
        await self.nc.subscribe("scoring.failed", cb=self._on_failed)
        log.info("pipeline subscriptions ready")

    # ---- старт цепочки ----

    async def submit(self, app: Application) -> ScoringResult:
        """Отправляет заявку в цепочку и ждёт финального результата."""
        if not app.task_id:
            app.task_id = str(uuid.uuid4())
        if not app.trace_id:
            app.trace_id = app.task_id

        pending = PendingTask(
            task_id=app.task_id,
            started_at=time.monotonic(),
            final_future=asyncio.get_running_loop().create_future(),
        )
        self.tasks[app.task_id] = pending
        pending.history.append({"stage": "submitted", "ts": time.time()})

        tracer = trace.get_tracer("orchestrator")
        with tracer.start_as_current_span("pipeline.submit") as span:
            span.set_attribute("task.id", app.task_id)
            span.set_attribute("client.id", app.client.id)
            try:
                async def publish_collect() -> None:
                    await self._publish_with_context("scoring.collect", app)

                await retry_async(
                    publish_collect,
                    attempts=settings.retry_max_attempts,
                    base_delay=0.5,
                    retry_on=(asyncio.TimeoutError, ConnectionError),
                )
                pending.history.append({"stage": "collect.published", "ts": time.time()})

                # Этап с аукционом запускается отдельно — после income.
                asyncio.create_task(self._run_auction_when_ready(app.task_id))

                # Ждём финального ответа (через scoring.completed).
                final_app = await asyncio.wait_for(
                    pending.final_future, timeout=settings.pipeline_timeout_sec
                )
                elapsed_ms = int((time.monotonic() - pending.started_at) * 1000)
                return ScoringResult(
                    task_id=app.task_id,
                    application=final_app,
                    elapsed_ms=elapsed_ms,
                    history=pending.history,
                )
            except (asyncio.TimeoutError, RetryError) as exc:
                elapsed_ms = int((time.monotonic() - pending.started_at) * 1000)
                log.error("pipeline failed: %s", exc)
                pending.history.append(
                    {"stage": "failed", "error": str(exc), "ts": time.time()}
                )
                return ScoringResult(
                    task_id=app.task_id,
                    application=app,
                    elapsed_ms=elapsed_ms,
                    error=str(exc),
                    history=pending.history,
                )
            finally:
                self.tasks.pop(app.task_id, None)

    # ---- этап аукциона ----

    async def _run_auction_when_ready(self, task_id: str) -> None:
        """После того как income-analyzer опубликует на scoring.risk.request,
        мы перехватываем сообщение, проводим аукцион и шлём заявку
        конкретному risk-evaluator'у в personal subject."""
        # Подписка на одноразовое сообщение от income-analyzer
        future_env: asyncio.Future[bytes] = (
            asyncio.get_running_loop().create_future()
        )

        async def on_income_done(msg: Any) -> None:
            if not future_env.done():
                future_env.set_result(msg.data)

        sub = await self.nc.subscribe(
            "scoring.risk.request", cb=on_income_done
        )

        try:
            data = await asyncio.wait_for(
                future_env, timeout=settings.pipeline_timeout_sec
            )
        except asyncio.TimeoutError:
            log.error("auction: income stage timed out for %s", task_id)
            await sub.unsubscribe()
            return
        await sub.unsubscribe()

        env = Envelope(**json.loads(data.decode()))
        if env.payload.task_id != task_id:
            # Не наша задача (две заявки одновременно).
            # Возвращаем сообщение в очередь не можем (NATS core),
            # просто публикуем заново для оркестратора этой задачи.
            await self.nc.publish("scoring.risk.request", data)
            return

        bid = await self._collect_and_select_bid(task_id)
        if bid is None:
            log.error("auction: no bidders for %s, falling back", task_id)
            # fallback: рассылаем по queue group (любой risk-evaluator подхватит).
            await self.nc.publish("scoring.risk.fallback", data)
            return

        if task_id in self.tasks:
            self.tasks[task_id].history.append(
                {
                    "stage": "auction.won",
                    "evaluator_id": bid.evaluator_id,
                    "cost": bid.cost,
                    "ts": time.time(),
                }
            )

        # Шлём заявку победителю в его personal subject.
        await self.nc.publish(f"scoring.risk.{bid.evaluator_id}", data)
        log.info("auction won by %s (cost=%s)", bid.evaluator_id, bid.cost)

    async def _collect_and_select_bid(self, task_id: str) -> Optional[Bid]:
        """Запрашивает ставки и выбирает победителя за timeout."""
        bids: List[Bid] = []

        async def on_bid(msg: Any) -> None:
            try:
                bids.append(Bid(**json.loads(msg.data.decode())))
            except Exception as exc:  # pragma: no cover
                log.warning("bad bid: %s", exc)

        sub = await self.nc.subscribe(f"auction.bid.resp.{task_id}", cb=on_bid)
        await self.nc.publish(
            "auction.bid.req",
            json.dumps({"task_id": task_id}).encode(),
        )
        await asyncio.sleep(settings.auction_timeout_sec)
        await sub.unsubscribe()
        return select_winner(bids)

    # ---- колбэки финала ----

    async def _on_completed(self, msg: Any) -> None:
        try:
            payload = json.loads(msg.data.decode())
            env = Envelope(**payload)
        except Exception as exc:
            log.error("decode completed: %s", exc)
            return
        task = self.tasks.get(env.payload.task_id)
        if task and not task.final_future.done():
            task.history.append({"stage": "completed", "ts": time.time()})
            task.final_future.set_result(env.payload)

    async def _on_failed(self, msg: Any) -> None:
        try:
            payload = json.loads(msg.data.decode())
        except Exception:
            return
        task_id = payload.get("task_id")
        task = self.tasks.get(task_id)
        if task and not task.final_future.done():
            task.history.append({"stage": "failed", "ts": time.time(), **payload})
            task.final_future.set_exception(RuntimeError(payload.get("error", "agent_failed")))

    # ---- утилиты ----

    async def _publish_with_context(self, subject: str, app: Application) -> None:
        carrier: Dict[str, str] = {}
        inject(carrier)
        env = Envelope(carrier=carrier, payload=app)
        data = env.model_dump_json().encode()
        await self.nc.publish(subject, data)

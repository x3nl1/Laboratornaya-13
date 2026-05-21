"""FastAPI-точка входа оркестратора.

Эндпоинты:
    POST /api/score   — запустить заявку через цепочку, дождаться результата.
    GET  /api/health  — простой пинг.
    GET  /api/agents  — кто живой по heartbeat'ам.
    GET  /api/tasks   — текущие выполняющиеся задачи.

Подключает:
    - подписки NATS (pipeline + heartbeat watcher),
    - фоновую задачу scaler'а,
    - OpenTelemetry для FastAPI.
"""

from __future__ import annotations

import asyncio
import json
import logging
from contextlib import asynccontextmanager
from typing import Any, Dict

import nats
from fastapi import FastAPI, HTTPException
from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor

from app.config import settings
from app.models import Application, ScoringResult
from app.pipeline import Pipeline
from app.scaler import DockerScaler, HeartbeatRegistry
from app.tracing import setup_tracing

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s %(levelname)-5s %(name)s: %(message)s",
)
log = logging.getLogger(__name__)


class AppState:
    """Контейнер для глобальных синглтонов приложения."""

    nc: Any = None
    pipeline: Pipeline | None = None
    registry: HeartbeatRegistry = HeartbeatRegistry()
    scaler: DockerScaler | None = None
    scaler_stop: asyncio.Event = asyncio.Event()
    scaler_task: asyncio.Task | None = None


state = AppState()


async def _on_heartbeat(msg: Any) -> None:
    try:
        data: Dict[str, Any] = json.loads(msg.data.decode())
    except Exception:
        return
    state.registry.update(
        agent_id=data.get("agent_id", "?"),
        in_flight=int(data.get("in_flight", 0)),
    )


@asynccontextmanager
async def lifespan(_: FastAPI):
    setup_tracing("orchestrator")

    state.nc = await nats.connect(settings.nats_url)
    log.info("connected to NATS: %s", settings.nats_url)

    state.pipeline = Pipeline(state.nc)
    await state.pipeline.setup_subscriptions()

    await state.nc.subscribe("agent.heartbeat", cb=_on_heartbeat)
    log.info("subscribed to agent.heartbeat")

    state.scaler = DockerScaler(state.registry)
    state.scaler_stop = asyncio.Event()
    state.scaler_task = asyncio.create_task(state.scaler.run(state.scaler_stop))

    try:
        yield
    finally:
        state.scaler_stop.set()
        if state.scaler_task is not None:
            try:
                await asyncio.wait_for(state.scaler_task, timeout=2.0)
            except asyncio.TimeoutError:
                state.scaler_task.cancel()
        if state.nc is not None:
            await state.nc.drain()


app = FastAPI(title="Lab13 Scoring Orchestrator", lifespan=lifespan)
FastAPIInstrumentor().instrument_app(app)


@app.get("/api/health")
async def health() -> Dict[str, Any]:
    return {
        "status": "ok",
        "agents_alive": len(state.registry.alive()),
        "tasks_in_flight": len(state.pipeline.tasks) if state.pipeline else 0,
    }


@app.get("/api/agents")
async def agents() -> Dict[str, Any]:
    return {
        "agents": [
            {
                "agent_id": a.agent_id,
                "in_flight": a.in_flight,
                "seen_at": a.seen_at,
            }
            for a in state.registry.alive().values()
        ]
    }


@app.get("/api/tasks")
async def tasks() -> Dict[str, Any]:
    if state.pipeline is None:
        return {"tasks": []}
    return {
        "tasks": [
            {
                "task_id": t.task_id,
                "started_at": t.started_at,
                "history": t.history,
            }
            for t in state.pipeline.tasks.values()
        ]
    }


@app.post("/api/score", response_model=ScoringResult)
async def score(application: Application) -> ScoringResult:
    if state.pipeline is None:
        raise HTTPException(status_code=503, detail="pipeline not ready")
    return await state.pipeline.submit(application)

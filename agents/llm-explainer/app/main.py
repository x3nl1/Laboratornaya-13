"""LLM-агент: подписан на scoring.explain, публикует scoring.completed."""

from __future__ import annotations

import asyncio
import json
import logging
import os
import signal
from typing import Any

import nats

from app.models import Application, Envelope
from app.prompt import build_prompt
from app.providers import Provider, from_env

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s %(levelname)-5s %(name)s: %(message)s",
)
log = logging.getLogger("llm-explainer")

SUBJECT_IN = "scoring.explain"
SUBJECT_OUT = "scoring.completed"
SUBJECT_HB = "agent.heartbeat"


async def run_once(provider: Provider, env: Envelope) -> Application:
    """Один проход: собираем промпт, дёргаем провайдер, кладём ответ."""
    prompt = build_prompt(env.payload)
    try:
        text = await provider.explain(prompt)
    except Exception as exc:
        log.error("provider %s failed: %s", provider.name, exc)
        text = (
            f"Не удалось сгенерировать объяснение через {provider.name}. "
            f"Решение: {env.payload.decision.outcome}."
        )
    env.payload.explanation = text
    return env.payload


async def main() -> None:
    nats_url = os.getenv("NATS_URL", "nats://localhost:4222")
    agent_id = os.getenv("AGENT_ID", "llm-1")
    provider = from_env()
    log.info("starting llm-explainer with provider=%s", provider.name)

    nc = await nats.connect(nats_url)
    log.info("connected to NATS: %s", nats_url)

    processed = 0

    async def on_msg(msg: Any) -> None:
        nonlocal processed
        try:
            env = Envelope(**json.loads(msg.data.decode()))
        except Exception as exc:
            log.error("decode envelope: %s", exc)
            return
        try:
            updated = await run_once(provider, env)
        except Exception as exc:  # pragma: no cover - safety net
            log.error("run_once failed: %s", exc)
            return
        out = Envelope(carrier=env.carrier, payload=updated)
        await nc.publish(SUBJECT_OUT, out.model_dump_json().encode())
        processed += 1
        log.info("explained task=%s outcome=%s",
                 updated.task_id, updated.decision.outcome)

    await nc.subscribe(SUBJECT_IN, queue="llm-explainer", cb=on_msg)

    stop = asyncio.Event()

    def _stop(*_: Any) -> None:  # pragma: no cover
        stop.set()

    try:
        loop = asyncio.get_running_loop()
        for sig in (signal.SIGINT, signal.SIGTERM):
            try:
                loop.add_signal_handler(sig, _stop)
            except NotImplementedError:  # pragma: no cover - Windows
                signal.signal(sig, lambda *_: _stop())
    except Exception:  # pragma: no cover
        pass

    async def heartbeat() -> None:
        while not stop.is_set():
            hb = {
                "agent_id": agent_id,
                "role": "llm-explainer",
                "processed": processed,
                "in_flight": 0,
            }
            try:
                await nc.publish(SUBJECT_HB, json.dumps(hb).encode())
            except Exception as exc:  # pragma: no cover
                log.warning("heartbeat: %s", exc)
            try:
                await asyncio.wait_for(stop.wait(), timeout=5.0)
            except asyncio.TimeoutError:
                continue

    log.info("llm-explainer ready (subject=%s)", SUBJECT_IN)
    await heartbeat()
    await nc.drain()


if __name__ == "__main__":  # pragma: no cover
    asyncio.run(main())

"""Динамическое масштабирование risk-evaluator через Docker API.

Логика проста: периодически смотрим длину очереди задач (через число
in-flight на агентов из heartbeat) и количество запущенных контейнеров.
Если нагрузка превышает порог, запускаем дополнительные реплики.
"""

from __future__ import annotations

import asyncio
import logging
import time
from dataclasses import dataclass
from typing import Dict, Optional

from app.config import settings

log = logging.getLogger(__name__)


@dataclass
class AgentLoad:
    """Снимок нагрузки одного агента."""

    agent_id: str
    in_flight: int
    seen_at: float


class HeartbeatRegistry:
    """In-memory реестр последних heartbeat'ов от агентов."""

    def __init__(self, ttl_sec: int = 30) -> None:
        self.ttl_sec = ttl_sec
        self._loads: Dict[str, AgentLoad] = {}

    def update(self, agent_id: str, in_flight: int) -> None:
        self._loads[agent_id] = AgentLoad(
            agent_id=agent_id,
            in_flight=in_flight,
            seen_at=time.monotonic(),
        )

    def alive(self) -> Dict[str, AgentLoad]:
        now = time.monotonic()
        return {
            aid: load
            for aid, load in self._loads.items()
            if now - load.seen_at < self.ttl_sec
        }

    def total_in_flight(self) -> int:
        return sum(l.in_flight for l in self.alive().values())


class DockerScaler:
    """Запускает дополнительные контейнеры risk-evaluator при перегрузке.

    В Windows-окружении без Docker (в тестах) клиент не создаётся,
    методы становятся no-op'ами.
    """

    def __init__(
        self,
        registry: HeartbeatRegistry,
        target_service: Optional[str] = None,
        threshold: Optional[int] = None,
        max_replicas: Optional[int] = None,
    ) -> None:
        self.registry = registry
        self.target_service = target_service or settings.scale_target_service
        self.threshold = threshold or settings.scale_threshold
        self.max_replicas = max_replicas or settings.scale_max_replicas
        self._client = None
        try:
            import docker  # type: ignore

            self._client = docker.from_env()
        except Exception as exc:  # pragma: no cover - в тестах ок
            log.warning("docker client unavailable: %s", exc)

    def replicas_running(self) -> int:
        if self._client is None:
            return 0
        try:
            containers = self._client.containers.list(
                filters={"name": self.target_service}
            )
            return len(containers)
        except Exception as exc:  # pragma: no cover
            log.warning("docker list failed: %s", exc)
            return 0

    def desired_replicas(self, in_flight: int, current: int) -> int:
        """Вычисляет целевое число реплик. Чистая функция — тестируется."""
        if in_flight <= self.threshold:
            return max(current, 1)
        target = (in_flight // max(self.threshold, 1)) + 1
        return min(target, self.max_replicas)

    async def tick(self) -> None:
        """Один шаг проверки. Вызывается из фоновой задачи."""
        in_flight = self.registry.total_in_flight()
        running = self.replicas_running()
        desired = self.desired_replicas(in_flight, running)

        if self._client is None:
            log.debug(
                "scaler tick (no-docker): in_flight=%s desired=%s",
                in_flight,
                desired,
            )
            return

        if desired > running:
            for i in range(desired - running):
                try:
                    name = f"{self.target_service}-auto-{int(time.time())}-{i}"
                    self._client.containers.run(  # pragma: no cover
                        image=f"{self.target_service}:latest",
                        name=name,
                        detach=True,
                        environment={
                            "AGENT_ID": name,
                            "NATS_URL": settings.nats_url,
                            "REDIS_URL": "redis:6379",
                        },
                        network="lab13_scoring-net",
                    )
                    log.info("scaled up: %s", name)
                except Exception as exc:  # pragma: no cover
                    log.error("failed to start replica: %s", exc)

    async def run(self, stop: asyncio.Event) -> None:
        """Бесконечный цикл с интервалом из настроек."""
        while not stop.is_set():
            try:
                await self.tick()
            except Exception as exc:  # pragma: no cover
                log.error("scaler tick error: %s", exc)
            try:
                await asyncio.wait_for(
                    stop.wait(), timeout=settings.scale_check_interval_sec
                )
            except asyncio.TimeoutError:
                continue

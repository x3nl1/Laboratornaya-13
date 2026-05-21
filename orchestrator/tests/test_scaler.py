"""Тесты для scaler-логики (без Docker)."""

from __future__ import annotations

import time

from app.scaler import DockerScaler, HeartbeatRegistry


def test_registry_records_and_returns_alive():
    reg = HeartbeatRegistry(ttl_sec=10)
    reg.update("a", 2)
    reg.update("b", 5)
    alive = reg.alive()
    assert set(alive) == {"a", "b"}
    assert reg.total_in_flight() == 7


def test_registry_drops_expired():
    reg = HeartbeatRegistry(ttl_sec=0)
    reg.update("a", 1)
    # Имитируем «давно было».
    reg._loads["a"].seen_at = time.monotonic() - 60
    assert reg.alive() == {}
    assert reg.total_in_flight() == 0


def test_desired_replicas_below_threshold_keeps_min_one():
    reg = HeartbeatRegistry()
    s = DockerScaler(reg, threshold=5, max_replicas=10)
    assert s.desired_replicas(in_flight=0, current=0) == 1
    assert s.desired_replicas(in_flight=4, current=2) == 2  # нельзя меньше current


def test_desired_replicas_above_threshold_scales_up():
    reg = HeartbeatRegistry()
    s = DockerScaler(reg, threshold=5, max_replicas=10)
    # 6 / 5 + 1 = 2 (целочисленное деление)
    assert s.desired_replicas(in_flight=6, current=1) == 2
    # 12 / 5 + 1 = 3
    assert s.desired_replicas(in_flight=12, current=1) == 3


def test_desired_replicas_capped_by_max():
    reg = HeartbeatRegistry()
    s = DockerScaler(reg, threshold=2, max_replicas=4)
    assert s.desired_replicas(in_flight=100, current=2) == 4


def test_threshold_zero_does_not_divide_by_zero():
    reg = HeartbeatRegistry()
    s = DockerScaler(reg, threshold=0, max_replicas=4)
    # threshold=0 трактуется как 1 (защита деления).
    assert s.desired_replicas(in_flight=5, current=1) >= 1

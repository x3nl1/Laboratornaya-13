"""Тесты HTTP-клиента дашборда. Моки через respx."""

from __future__ import annotations

import httpx
import pytest
import respx

from dash.client import OrchestratorClient


def _client() -> OrchestratorClient:
    return OrchestratorClient("http://orch.test")


@respx.mock
def test_health():
    respx.get("http://orch.test/api/health").mock(
        return_value=httpx.Response(200, json={"status": "ok", "agents_alive": 3,
                                              "tasks_in_flight": 1})
    )
    out = _client().health()
    assert out["status"] == "ok"
    assert out["agents_alive"] == 3


@respx.mock
def test_agents():
    respx.get("http://orch.test/api/agents").mock(
        return_value=httpx.Response(200, json={"agents": [{"agent_id": "a1"}]})
    )
    out = _client().agents()
    assert out["agents"][0]["agent_id"] == "a1"


@respx.mock
def test_tasks():
    respx.get("http://orch.test/api/tasks").mock(
        return_value=httpx.Response(200, json={"tasks": []})
    )
    assert _client().tasks() == {"tasks": []}


@respx.mock
def test_score():
    expected = {"task_id": "t-1", "application": {}, "elapsed_ms": 100, "history": []}
    respx.post("http://orch.test/api/score").mock(
        return_value=httpx.Response(200, json=expected)
    )
    out = _client().score({"client": {"id": "X"}, "request": {"amount": 1, "term_months": 1}})
    assert out["task_id"] == "t-1"


@respx.mock
def test_health_raises_on_500():
    respx.get("http://orch.test/api/health").mock(
        return_value=httpx.Response(500, text="boom")
    )
    with pytest.raises(httpx.HTTPStatusError):
        _client().health()

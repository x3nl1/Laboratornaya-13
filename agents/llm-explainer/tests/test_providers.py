"""Тесты провайдеров LLM."""

from __future__ import annotations

import os

import pytest

from app.providers import (
    DeepSeekProvider,
    OllamaProvider,
    StubProvider,
    from_env,
)


async def test_stub_returns_text():
    s = StubProvider()
    out = await s.explain("Объясни")
    assert "stub-explainer" in out


def test_from_env_defaults_to_stub(monkeypatch):
    monkeypatch.delenv("LLM_PROVIDER", raising=False)
    p = from_env()
    assert isinstance(p, StubProvider)


def test_from_env_deepseek_with_key(monkeypatch):
    monkeypatch.setenv("LLM_PROVIDER", "deepseek")
    monkeypatch.setenv("LLM_API_KEY", "sk-test")
    p = from_env()
    assert isinstance(p, DeepSeekProvider)
    assert p.api_key == "sk-test"


def test_from_env_deepseek_without_key_falls_back_to_stub(monkeypatch):
    monkeypatch.setenv("LLM_PROVIDER", "deepseek")
    monkeypatch.delenv("LLM_API_KEY", raising=False)
    p = from_env()
    assert isinstance(p, StubProvider)


def test_from_env_ollama(monkeypatch):
    monkeypatch.setenv("LLM_PROVIDER", "ollama")
    monkeypatch.setenv("OLLAMA_URL", "http://example:11434")
    monkeypatch.setenv("LLM_MODEL", "llama3.1:8b")
    p = from_env()
    assert isinstance(p, OllamaProvider)
    assert p.base_url == "http://example:11434"
    assert p.model == "llama3.1:8b"


def test_from_env_unknown_falls_back_to_stub(monkeypatch):
    monkeypatch.setenv("LLM_PROVIDER", "no-such-provider")
    p = from_env()
    assert isinstance(p, StubProvider)

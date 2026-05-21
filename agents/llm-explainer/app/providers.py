"""Провайдеры LLM: stub (детерминированный), DeepSeek API, Ollama.

Все три реализуют один протокол `Provider.explain(prompt) -> str`,
поэтому остальную систему не волнует, кто внутри.
"""

from __future__ import annotations

import logging
import os
from typing import Protocol

import httpx

log = logging.getLogger(__name__)


class Provider(Protocol):
    name: str

    async def explain(self, prompt: str) -> str: ...


class StubProvider:
    """Детерминированный провайдер для тестов и оффлайн-режима."""

    name = "stub"

    async def explain(self, prompt: str) -> str:
        # Возвращаем первые 240 символов промпта c пометкой —
        # достаточно, чтобы система end-to-end давала валидный ответ.
        text = prompt.strip().splitlines()[-1] if prompt.strip() else "no input"
        return f"[stub-explainer] {text[:240]}"


class DeepSeekProvider:
    """OpenAI-совместимый клиент DeepSeek (api.deepseek.com)."""

    name = "deepseek"
    base_url = "https://api.deepseek.com"

    def __init__(self, api_key: str, model: str = "deepseek-chat",
                 timeout: float = 30.0) -> None:
        self.api_key = api_key
        self.model = model
        self.timeout = timeout

    async def explain(self, prompt: str) -> str:
        url = f"{self.base_url}/chat/completions"
        headers = {
            "Authorization": f"Bearer {self.api_key}",
            "Content-Type": "application/json",
        }
        body = {
            "model": self.model,
            "messages": [
                {"role": "system",
                 "content": "Ты — банковский аналитик. Кратко (3–5 предложений) "
                            "объясняй решение по кредитной заявке на русском языке."},
                {"role": "user", "content": prompt},
            ],
            "temperature": 0.3,
            "max_tokens": 350,
        }
        async with httpx.AsyncClient(timeout=self.timeout) as client:
            r = await client.post(url, headers=headers, json=body)
            r.raise_for_status()
            data = r.json()
            return data["choices"][0]["message"]["content"].strip()


class OllamaProvider:
    """Локальная LLM через Ollama HTTP API."""

    name = "ollama"

    def __init__(self, base_url: str = "http://localhost:11434",
                 model: str = "llama3.1:8b", timeout: float = 60.0) -> None:
        self.base_url = base_url.rstrip("/")
        self.model = model
        self.timeout = timeout

    async def explain(self, prompt: str) -> str:
        url = f"{self.base_url}/api/generate"
        body = {
            "model": self.model,
            "prompt": (
                "Ты — банковский аналитик. Кратко (3–5 предложений) "
                "объясни решение по кредитной заявке на русском языке.\n\n"
                + prompt
            ),
            "stream": False,
        }
        async with httpx.AsyncClient(timeout=self.timeout) as client:
            r = await client.post(url, json=body)
            r.raise_for_status()
            return r.json().get("response", "").strip()


def from_env() -> Provider:
    """Создаёт провайдера по переменным окружения.

    LLM_PROVIDER:
        - "stub"     -> StubProvider (по умолчанию)
        - "deepseek" -> DeepSeekProvider (нужен LLM_API_KEY)
        - "ollama"   -> OllamaProvider (нужен OLLAMA_URL, опционально)
    """
    kind = (os.getenv("LLM_PROVIDER") or "stub").lower()
    if kind == "deepseek":
        key = os.getenv("LLM_API_KEY", "").strip()
        if not key:
            log.warning("LLM_PROVIDER=deepseek but LLM_API_KEY is empty; "
                        "falling back to stub")
            return StubProvider()
        return DeepSeekProvider(
            api_key=key,
            model=os.getenv("LLM_MODEL", "deepseek-chat"),
        )
    if kind == "ollama":
        return OllamaProvider(
            base_url=os.getenv("OLLAMA_URL", "http://localhost:11434"),
            model=os.getenv("LLM_MODEL", "llama3.1:8b"),
        )
    return StubProvider()

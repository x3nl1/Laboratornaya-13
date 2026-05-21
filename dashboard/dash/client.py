"""HTTP-клиент дашборда: тонкая обёртка над FastAPI оркестратора."""

from __future__ import annotations

from typing import Any, Dict

import httpx


class OrchestratorClient:
    """Минимальный клиент. Все методы синхронны — Streamlit это любит."""

    def __init__(self, base_url: str, timeout: float = 60.0) -> None:
        self.base_url = base_url.rstrip("/")
        self.timeout = timeout

    def health(self) -> Dict[str, Any]:
        with httpx.Client(timeout=self.timeout) as c:
            r = c.get(f"{self.base_url}/api/health")
            r.raise_for_status()
            return r.json()

    def agents(self) -> Dict[str, Any]:
        with httpx.Client(timeout=self.timeout) as c:
            r = c.get(f"{self.base_url}/api/agents")
            r.raise_for_status()
            return r.json()

    def tasks(self) -> Dict[str, Any]:
        with httpx.Client(timeout=self.timeout) as c:
            r = c.get(f"{self.base_url}/api/tasks")
            r.raise_for_status()
            return r.json()

    def score(self, application: Dict[str, Any]) -> Dict[str, Any]:
        with httpx.Client(timeout=self.timeout) as c:
            r = c.post(f"{self.base_url}/api/score", json=application)
            r.raise_for_status()
            return r.json()

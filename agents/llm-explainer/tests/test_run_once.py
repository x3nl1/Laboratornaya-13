"""Тесты конвейера: build_prompt -> provider -> заполнение explanation."""

from __future__ import annotations

from app.main import run_once
from app.models import (
    Application,
    Client,
    Decision,
    Envelope,
    Enrichment,
    IncomeAnalysis,
    Request,
    Risk,
)


class FakeProvider:
    """Запоминает последний промпт, возвращает фиксированный ответ."""

    name = "fake"

    def __init__(self) -> None:
        self.last_prompt = ""

    async def explain(self, prompt: str) -> str:
        self.last_prompt = prompt
        return "Решение одобрено: низкий риск, стабильный доход."


class FailingProvider:
    name = "broken"

    async def explain(self, prompt: str) -> str:
        raise RuntimeError("API down")


def _envelope(outcome: str = "approved") -> Envelope:
    app = Application(
        task_id="t-2",
        client=Client(id="C-2", monthly_income=70000),
        request=Request(amount=200000, term_months=12),
        enrichment=Enrichment(),
        income_analysis=IncomeAnalysis(pti=0.25, dti=0.3, income_stability="stable"),
        risk=Risk(score=0.18, evaluator_id="risk-1", factors=["good_history"]),
        decision=Decision(
            outcome=outcome,
            approved_amount=200000,
            interest_rate=13.5,
            reasons=["low_risk"],
        ),
    )
    return Envelope(carrier={}, payload=app)


async def test_run_once_fills_explanation():
    p = FakeProvider()
    app = await run_once(p, _envelope())
    assert app.explanation.startswith("Решение одобрено")
    assert "approved" in p.last_prompt


async def test_run_once_returns_fallback_text_on_failure():
    app = await run_once(FailingProvider(), _envelope())
    assert app.explanation
    assert "broken" in app.explanation

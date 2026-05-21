"""Тесты сборки промпта."""

from __future__ import annotations

from app.models import (
    Application,
    Client,
    Decision,
    Enrichment,
    IncomeAnalysis,
    Request,
    Risk,
)
from app.prompt import build_prompt


def _app(outcome: str = "approved") -> Application:
    return Application(
        task_id="t-1",
        client=Client(
            id="C-1",
            full_name="Иван Иванов",
            age=30,
            monthly_income=80000,
            monthly_expenses=30000,
            existing_debts=10000,
            employment_years=5,
            credit_history_score=720,
        ),
        request=Request(amount=300000, term_months=12, purpose="consumer"),
        enrichment=Enrichment(blacklisted=False, region_risk=0.1),
        income_analysis=IncomeAnalysis(pti=0.3, dti=0.4, income_stability="stable"),
        risk=Risk(score=0.2, evaluator_id="risk-1", factors=["good_history"]),
        decision=Decision(
            outcome=outcome,
            approved_amount=300000,
            interest_rate=14.0,
            reasons=["low_risk"],
        ),
    )


def test_build_prompt_contains_key_facts():
    p = build_prompt(_app())
    assert "300000" in p
    assert "approved" in p
    assert "14.0" in p
    assert "low_risk" in p
    # Проверяем, что есть инструкция к LLM.
    assert "Объясни" in p


def test_build_prompt_handles_empty_factors():
    app = _app()
    app.risk.factors = []
    p = build_prompt(app)
    assert "нет" in p

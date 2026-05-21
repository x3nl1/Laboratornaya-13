"""Тесты на готовые сэмплы заявок."""

from __future__ import annotations

from dash.samples import SAMPLES, borderline_client, good_client, risky_client


def test_samples_have_required_fields():
    for name, factory in SAMPLES.items():
        s = factory()
        assert "client" in s and "request" in s, name
        c = s["client"]
        for field in ("id", "monthly_income", "credit_history_score"):
            assert field in c, f"{name}: {field}"
        r = s["request"]
        assert r["amount"] > 0
        assert r["term_months"] > 0


def test_risky_is_riskier_than_good():
    g = good_client()["client"]
    r = risky_client()["client"]
    assert g["credit_history_score"] > r["credit_history_score"]
    assert g["monthly_income"] > r["monthly_income"]


def test_borderline_is_in_between():
    g = good_client()["client"]["credit_history_score"]
    b = borderline_client()["client"]["credit_history_score"]
    r = risky_client()["client"]["credit_history_score"]
    assert r < b < g

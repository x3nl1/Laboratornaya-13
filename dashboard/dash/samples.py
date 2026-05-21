"""Готовые примеры заявок для быстрого ручного запуска."""

from __future__ import annotations

from typing import Any, Dict


def good_client() -> Dict[str, Any]:
    return {
        "client": {
            "id": "C-100500",
            "full_name": "Иванов Иван Иванович",
            "age": 34,
            "monthly_income": 95000,
            "monthly_expenses": 30000,
            "existing_debts": 5000,
            "employment_years": 6,
            "credit_history_score": 740,
        },
        "request": {"amount": 500000, "term_months": 24, "purpose": "consumer"},
    }


def borderline_client() -> Dict[str, Any]:
    return {
        "client": {
            "id": "B-200",
            "full_name": "Петров Пётр Петрович",
            "age": 27,
            "monthly_income": 60000,
            "monthly_expenses": 35000,
            "existing_debts": 18000,
            "employment_years": 3,
            "credit_history_score": 640,
        },
        "request": {"amount": 350000, "term_months": 36, "purpose": "consumer"},
    }


def risky_client() -> Dict[str, Any]:
    return {
        "client": {
            "id": "C-666",
            "full_name": "Васильев Василий Васильевич",
            "age": 22,
            "monthly_income": 35000,
            "monthly_expenses": 30000,
            "existing_debts": 50000,
            "employment_years": 1,
            "credit_history_score": 480,
        },
        "request": {"amount": 800000, "term_months": 60, "purpose": "consumer"},
    }


SAMPLES = {
    "Хороший клиент": good_client,
    "Пограничная заявка": borderline_client,
    "Высокорисковая заявка": risky_client,
}

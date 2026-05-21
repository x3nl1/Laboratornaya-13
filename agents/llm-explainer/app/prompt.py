"""Сборка промпта из доменной заявки."""

from __future__ import annotations

from app.models import Application


def build_prompt(app: Application) -> str:
    """Готовит промпт для LLM на основе заполненной заявки.

    Чистая функция — её можно полностью покрыть юнит-тестами,
    не дёргая никаких сетевых сервисов.
    """
    c = app.client
    r = app.request
    ia = app.income_analysis
    risk = app.risk
    d = app.decision

    lines = [
        "Заявка на потребительский кредит.",
        f"Клиент: {c.full_name or c.id}, возраст {c.age}, "
        f"стаж {c.employment_years} лет, кредитная история {c.credit_history_score}.",
        f"Запрошено: {r.amount:.0f} руб. на {r.term_months} мес.",
        f"Финансы: доход {c.monthly_income:.0f}, расходы {c.monthly_expenses:.0f}, "
        f"текущие долги {c.existing_debts:.0f}.",
        f"Анализ: PTI={ia.pti}, DTI={ia.dti}, стабильность дохода: {ia.income_stability}.",
        f"Риск: {risk.score} (факторы: {', '.join(risk.factors) or 'нет'}).",
        f"Решение: {d.outcome}, "
        f"одобрено {d.approved_amount:.0f} руб., ставка {d.interest_rate}% "
        f"(основания: {', '.join(d.reasons) or 'нет'}).",
        "",
        "Объясни решение клиенту простым языком: 3–5 предложений на русском.",
    ]
    return "\n".join(lines)

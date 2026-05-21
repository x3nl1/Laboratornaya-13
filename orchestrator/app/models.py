"""Pydantic-модели — зеркало Go-структур из shared/proto/messages.md."""

from __future__ import annotations

from typing import Any, Dict, List, Optional

from pydantic import BaseModel, Field


class Client(BaseModel):
    id: str
    full_name: str = Field(default="")
    age: int = 0
    monthly_income: float = 0
    monthly_expenses: float = 0
    existing_debts: float = 0
    employment_years: int = 0
    credit_history_score: int = 0


class Request(BaseModel):
    amount: float
    term_months: int
    purpose: str = "consumer"


class Enrichment(BaseModel):
    blacklisted: bool = False
    region_risk: float = 0.0


class IncomeAnalysis(BaseModel):
    pti: float = 0.0
    dti: float = 0.0
    income_stability: str = ""


class Risk(BaseModel):
    score: float = 0.0
    evaluator_id: str = ""
    factors: List[str] = Field(default_factory=list)


class Decision(BaseModel):
    outcome: str = ""
    approved_amount: float = 0.0
    interest_rate: float = 0.0
    reasons: List[str] = Field(default_factory=list)


class Application(BaseModel):
    trace_id: str = ""
    task_id: str = ""
    client: Client
    request: Request
    enrichment: Enrichment = Field(default_factory=Enrichment)
    income_analysis: IncomeAnalysis = Field(default_factory=IncomeAnalysis)
    risk: Risk = Field(default_factory=Risk)
    decision: Decision = Field(default_factory=Decision)
    explanation: str = ""


class Bid(BaseModel):
    task_id: str
    evaluator_id: str
    cost: float
    skill: float = 0.5
    load: int = 0
    available: bool = True


class Envelope(BaseModel):
    """Конверт для NATS: trace-контекст + полезная нагрузка."""

    carrier: Dict[str, str] = Field(default_factory=dict)
    payload: Application


class ScoringResult(BaseModel):
    """Финальный результат, возвращаемый клиенту API."""

    task_id: str
    application: Application
    elapsed_ms: int
    error: Optional[str] = None
    history: List[Dict[str, Any]] = Field(default_factory=list)

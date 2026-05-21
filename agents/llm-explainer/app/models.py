"""Pydantic-модели заявки (зеркало Go-структур)."""

from __future__ import annotations

from typing import Dict, List

from pydantic import BaseModel, Field


class Client(BaseModel):
    id: str
    full_name: str = ""
    age: int = 0
    monthly_income: float = 0
    monthly_expenses: float = 0
    existing_debts: float = 0
    employment_years: int = 0
    credit_history_score: int = 0


class Request(BaseModel):
    amount: float = 0
    term_months: int = 0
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


class Envelope(BaseModel):
    carrier: Dict[str, str] = Field(default_factory=dict)
    payload: Application

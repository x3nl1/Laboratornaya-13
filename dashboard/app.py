"""Streamlit-панель для мониторинга мультиагентной системы скоринга.

Что показывает:
  - живые агенты (heartbeat) и их нагрузка;
  - текущие задачи в pipeline и их этапы;
  - форма ручного запуска заявки + готовые примеры;
  - результат с разбивкой по этапам и историей.
"""

from __future__ import annotations

import json
import os
from datetime import datetime
from typing import Any, Dict

import httpx
import pandas as pd
import streamlit as st

from dash.client import OrchestratorClient
from dash.samples import SAMPLES

ORCH_URL = os.getenv("ORCHESTRATOR_URL", "http://localhost:8000")
client = OrchestratorClient(ORCH_URL)

st.set_page_config(
    page_title="Lab13 — Кредитный скоринг",
    page_icon="💳",
    layout="wide",
)


# -------------------- helpers --------------------
def _safe_call(fn, default):
    try:
        return fn()
    except (httpx.HTTPError, httpx.RequestError) as exc:
        st.error(f"Не получилось дотянуться до оркестратора: {exc}")
        return default


def _fmt_money(x: float) -> str:
    return f"{x:,.0f} ₽".replace(",", " ")


# -------------------- header --------------------
st.title("💳 Кредитный скоринг — мультиагентная система")
st.caption(f"Оркестратор: {ORCH_URL}")

health = _safe_call(client.health, {"status": "down", "agents_alive": 0,
                                    "tasks_in_flight": 0})
col1, col2, col3 = st.columns(3)
col1.metric("Статус", health.get("status", "?"))
col2.metric("Активных агентов", health.get("agents_alive", 0))
col3.metric("Задач в работе", health.get("tasks_in_flight", 0))


# -------------------- agents --------------------
st.subheader("Агенты (живые heartbeat'ы)")
agents = _safe_call(client.agents, {"agents": []}).get("agents", [])
if agents:
    df = pd.DataFrame(agents)
    df["seen_ago"] = "только что"  # точное вычисление потребовало бы общих часов
    st.dataframe(df, use_container_width=True, hide_index=True)
else:
    st.info("Нет heartbeat'ов. Если агенты только что стартовали — подождите 5 секунд.")


# -------------------- tasks --------------------
st.subheader("Задачи в pipeline")
tasks = _safe_call(client.tasks, {"tasks": []}).get("tasks", [])
if tasks:
    for t in tasks:
        with st.expander(f"task {t['task_id']}"):
            st.json(t)
else:
    st.info("Сейчас нет выполняющихся задач.")


# -------------------- run --------------------
st.subheader("Запустить заявку")

sample_name = st.selectbox("Готовый пример", list(SAMPLES.keys()))
default_payload = SAMPLES[sample_name]()
payload_text = st.text_area(
    "JSON-заявка (можно править вручную)",
    value=json.dumps(default_payload, ensure_ascii=False, indent=2),
    height=300,
)

if st.button("Отправить в скоринг", type="primary"):
    try:
        payload: Dict[str, Any] = json.loads(payload_text)
    except json.JSONDecodeError as exc:
        st.error(f"JSON невалидный: {exc}")
    else:
        with st.spinner("Цепочка агентов работает..."):
            try:
                result = client.score(payload)
            except httpx.HTTPStatusError as exc:
                st.error(f"Ошибка от оркестратора: {exc.response.text}")
                result = None
            except httpx.RequestError as exc:
                st.error(f"Сеть/таймаут: {exc}")
                result = None

        if result:
            err = result.get("error")
            elapsed = result.get("elapsed_ms", 0)
            outcome = result["application"]["decision"].get("outcome", "?")

            cols = st.columns(3)
            cols[0].metric("Решение", outcome)
            cols[1].metric("Время, мс", elapsed)
            cols[2].metric("Ошибка?", "да" if err else "нет")

            if err:
                st.error(err)

            st.markdown("##### Заявка после прогона")
            st.json(result["application"])

            st.markdown("##### История этапов")
            history = result.get("history", [])
            if history:
                hist_df = pd.DataFrame(history)
                if "ts" in hist_df.columns:
                    hist_df["ts"] = hist_df["ts"].apply(
                        lambda x: datetime.fromtimestamp(x).strftime("%H:%M:%S.%f")[:-3]
                        if isinstance(x, (int, float))
                        else x
                    )
                st.dataframe(hist_df, use_container_width=True, hide_index=True)


st.divider()
st.caption(
    "Лаб. работа №13. Вариант 19 — Финтех: кредитный скоринг. "
    "Цепочка: data-collector → income-analyzer → "
    "(аукцион) risk-evaluator → decision-maker → llm-explainer."
)

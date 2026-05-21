"""Логика выбора победителя аукциона.

Оркестратор шлёт `auction.bid.req` с task_id, экземпляры risk-evaluator
отвечают на `auction.bid.resp.<task_id>`. Здесь только функция выбора —
её удобно тестировать без NATS.
"""

from __future__ import annotations

from typing import Iterable, Optional

from app.models import Bid


def select_winner(bids: Iterable[Bid]) -> Optional[Bid]:
    """Выбирает лучшую ставку.

    Правила:
        1. Только доступные (`available == True`).
        2. Минимальный `cost`.
        3. При равных `cost` — выше `skill`.
        4. При равных `cost` и `skill` — меньше `load`.

    Если доступных ставок нет, возвращает None.
    """
    available = [b for b in bids if b.available]
    if not available:
        return None
    available.sort(key=lambda b: (b.cost, -b.skill, b.load))
    return available[0]

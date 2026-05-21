"""Тесты выбора победителя аукциона."""

from __future__ import annotations

import pytest

from app.auction import select_winner
from app.models import Bid


def _bid(eid: str, cost: float, skill: float = 0.5, load: int = 0,
         available: bool = True) -> Bid:
    return Bid(
        task_id="t-1",
        evaluator_id=eid,
        cost=cost,
        skill=skill,
        load=load,
        available=available,
    )


def test_picks_lowest_cost():
    bids = [_bid("a", 1.5), _bid("b", 1.0), _bid("c", 2.0)]
    winner = select_winner(bids)
    assert winner is not None
    assert winner.evaluator_id == "b"


def test_skips_unavailable():
    bids = [_bid("a", 0.5, available=False), _bid("b", 1.0, available=True)]
    winner = select_winner(bids)
    assert winner is not None and winner.evaluator_id == "b"


def test_returns_none_when_all_unavailable():
    bids = [_bid("a", 0.5, available=False), _bid("b", 0.5, available=False)]
    assert select_winner(bids) is None


def test_returns_none_for_empty_list():
    assert select_winner([]) is None


def test_tiebreak_by_skill_then_load():
    bids = [
        _bid("a", 1.0, skill=0.5, load=0),
        _bid("b", 1.0, skill=0.9, load=3),
        _bid("c", 1.0, skill=0.9, load=1),
    ]
    winner = select_winner(bids)
    # Победитель — с лучшим skill (0.9) и меньшим load (1).
    assert winner is not None
    assert winner.evaluator_id == "c"


@pytest.mark.parametrize(
    "costs,expected",
    [
        ([2.0, 1.0, 3.0], 1),  # индекс минимума
        ([0.5, 0.5, 0.5], 0),  # все равны — берётся первый
        ([10.0], 0),
    ],
)
def test_parametrised_cost_selection(costs, expected):
    bids = [_bid(f"e{i}", c) for i, c in enumerate(costs)]
    winner = select_winner(bids)
    assert winner is not None
    assert winner.evaluator_id == f"e{expected}"

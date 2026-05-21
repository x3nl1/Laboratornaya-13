"""Утилиты для retry с экспоненциальным backoff."""

from __future__ import annotations

import asyncio
from typing import Awaitable, Callable, TypeVar

T = TypeVar("T")


class RetryError(Exception):
    """Все попытки исчерпаны."""


async def retry_async(
    fn: Callable[[], Awaitable[T]],
    *,
    attempts: int = 3,
    base_delay: float = 0.5,
    max_delay: float = 5.0,
    retry_on: tuple[type[BaseException], ...] = (asyncio.TimeoutError,),
) -> T:
    """Запускает корутину с retry до `attempts` раз.

    Между попытками ждёт `base_delay * 2**i`, ограничено `max_delay`.
    Если последняя попытка упала — поднимает RetryError.
    """
    if attempts < 1:
        raise ValueError("attempts must be >= 1")

    last_exc: BaseException | None = None
    for i in range(attempts):
        try:
            return await fn()
        except retry_on as exc:
            last_exc = exc
            if i == attempts - 1:
                break
            delay = min(base_delay * (2 ** i), max_delay)
            await asyncio.sleep(delay)
    raise RetryError(f"failed after {attempts} attempts: {last_exc}") from last_exc

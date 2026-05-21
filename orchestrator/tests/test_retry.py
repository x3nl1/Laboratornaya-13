"""Тесты retry-обёртки."""

from __future__ import annotations

import asyncio

import pytest

from app.retry import RetryError, retry_async


async def test_returns_first_success():
    calls = 0

    async def fn():
        nonlocal calls
        calls += 1
        return "ok"

    assert await retry_async(fn, attempts=3, base_delay=0.01) == "ok"
    assert calls == 1


async def test_retries_on_timeout_then_succeeds():
    calls = 0

    async def fn():
        nonlocal calls
        calls += 1
        if calls < 3:
            raise asyncio.TimeoutError
        return "ok"

    assert await retry_async(fn, attempts=5, base_delay=0.01) == "ok"
    assert calls == 3


async def test_raises_retry_error_after_max_attempts():
    calls = 0

    async def fn():
        nonlocal calls
        calls += 1
        raise asyncio.TimeoutError

    with pytest.raises(RetryError):
        await retry_async(fn, attempts=3, base_delay=0.01)
    assert calls == 3


async def test_does_not_retry_other_exceptions():
    async def fn():
        raise ValueError("boom")

    with pytest.raises(ValueError):
        await retry_async(fn, attempts=3, base_delay=0.01)


async def test_invalid_attempts_raises():
    async def fn():
        return None

    with pytest.raises(ValueError):
        await retry_async(fn, attempts=0)

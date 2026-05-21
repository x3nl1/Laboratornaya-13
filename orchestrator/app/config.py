"""Конфиг оркестратора. Читается из переменных окружения."""

from __future__ import annotations

import os
from dataclasses import dataclass


@dataclass(frozen=True)
class Settings:
    nats_url: str = os.getenv("NATS_URL", "nats://localhost:4222")
    otel_endpoint: str = os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318")

    # Pipeline
    pipeline_timeout_sec: int = int(os.getenv("PIPELINE_TIMEOUT_SEC", "30"))
    auction_timeout_sec: float = float(os.getenv("AUCTION_TIMEOUT_SEC", "1.5"))
    retry_max_attempts: int = int(os.getenv("RETRY_MAX_ATTEMPTS", "3"))

    # Scaler
    scale_threshold: int = int(os.getenv("SCALE_THRESHOLD", "5"))
    scale_max_replicas: int = int(os.getenv("SCALE_MAX_REPLICAS", "5"))
    scale_target_service: str = os.getenv("SCALE_TARGET_SERVICE", "lab13-risk-evaluator")
    scale_check_interval_sec: int = int(os.getenv("SCALE_CHECK_INTERVAL_SEC", "10"))


settings = Settings()

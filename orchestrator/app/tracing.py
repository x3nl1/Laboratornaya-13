"""Инициализация OpenTelemetry-трейсера для оркестратора."""

from __future__ import annotations

import logging

from opentelemetry import trace
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor

from app.config import settings

log = logging.getLogger(__name__)


def setup_tracing(service_name: str = "orchestrator") -> None:
    """Поднимает TracerProvider и BatchSpanProcessor с OTLP-HTTP экспортом."""
    try:
        resource = Resource.create(
            {
                "service.name": service_name,
                "service.version": "1.0.0",
            }
        )
        provider = TracerProvider(resource=resource)
        exporter = OTLPSpanExporter(endpoint=f"{settings.otel_endpoint}/v1/traces")
        provider.add_span_processor(BatchSpanProcessor(exporter))
        trace.set_tracer_provider(provider)
        log.info("tracing initialised: %s", settings.otel_endpoint)
    except Exception as exc:  # pragma: no cover - не валим сервис
        log.warning("tracing init failed: %s", exc)


def tracer():
    """Шорткат для получения текущего трейсера."""
    return trace.get_tracer("orchestrator")

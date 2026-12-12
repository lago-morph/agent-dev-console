# shellcheck shell=bash disable=SC2034
# Settings of area gateway, shared by install.sh and smoke.sh. Sourced after ../lib.sh.
#
# RUNTIME_NS: the namespace kagent watches for the console's Agents (04 §9.2 <runtime-ns>).
#   Default adc-runtime as on the spike cluster until the owner answers question 5 of bead
#   adc-njl.1 (namespace naming); override with ADC_RUNTIME_NS.
# OTEL_HOST: the platform OpenTelemetry Collector Service, default as in 04 §9.1
#   (otel-collector.observability.svc); its ports 4317 (gRPC) and 4318 (HTTP) are area
#   telemetry/collector's. Override with ADC_OTEL_HOST.
RUNTIME_NS="${ADC_RUNTIME_NS:-adc-runtime}"
OTEL_HOST="${ADC_OTEL_HOST:-otel-collector.observability.svc}"
GW_DIR="${PLATFORM_DIR}/gateway"

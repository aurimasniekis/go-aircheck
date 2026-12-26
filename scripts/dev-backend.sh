#!/bin/sh
# Builds and runs the server for development behind the Vite dev server, with
# every module on. DEV_PUBLIC is the origin browsers use: the Vite server's.
set -eu
cd "$(dirname "$0")/.."
go build -o bin/aircheck ./cmd/aircheck
export AIRCHECK_HTTP_LISTEN="${AIRCHECK_HTTP_LISTEN:-127.0.0.1:8097}"
export AIRCHECK_HTTP_EXTERNAL_URL="${DEV_PUBLIC:-http://127.0.0.1:5173}"
export AIRCHECK_HTTP_TRUSTED_PROXIES="${AIRCHECK_HTTP_TRUSTED_PROXIES:-127.0.0.1/32}"
export AIRCHECK_DATA_DIR="${AIRCHECK_DATA_DIR:-.data/dev}"
export AIRCHECK_LOG_FORMAT="${AIRCHECK_LOG_FORMAT:-text}"
export AIRCHECK_BOOTSTRAP_PASSWORD="${AIRCHECK_BOOTSTRAP_PASSWORD:-development-only}"
export AIRCHECK_FEATURES_MCP="${AIRCHECK_FEATURES_MCP:-true}"
export AIRCHECK_FEATURES_PULSE="${AIRCHECK_FEATURES_PULSE:-true}"
export AIRCHECK_FEATURES_WEBHOOKS="${AIRCHECK_FEATURES_WEBHOOKS:-true}"
exec ./bin/aircheck serve

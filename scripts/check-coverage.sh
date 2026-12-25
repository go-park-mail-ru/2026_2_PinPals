#!/usr/bin/env bash
set -euo pipefail

temp=$(mktemp -d)
container=
cleanup() {
    if [[ -n "$container" ]]; then docker rm -f "$container" >/dev/null; fi
    if [[ -n "${PINPALS_KEEP_COVERAGE_WORK:-}" ]]; then
        printf 'Coverage work directory: %s\n' "$temp"
    else
        rm -rf "$temp"
    fi
}
trap cleanup EXIT

export POSTGRES_HOST=127.0.0.1 POSTGRES_USER=postgres POSTGRES_DB=postgres
export POSTGRES_PASSWORD=local-disposable-coverage
export POSTGRES_SSLMODE=disable
image=postgres:16-alpine

# An externally provided database must be disposable and empty.
if [[ -n "${PINPALS_TEST_DB_PORT:-}" ]]; then
    export POSTGRES_INTERNAL_PORT="$PINPALS_TEST_DB_PORT"
    export POSTGRES_PASSWORD="${PINPALS_TEST_DB_PASSWORD:-$POSTGRES_PASSWORD}"
    export POSTGRES_DB="${PINPALS_TEST_DB_NAME:-postgres}"
else
    container=$(docker run --rm -d -e POSTGRES_PASSWORD -p 127.0.0.1::5432 "$image")
    for ((attempt=0; attempt<30; attempt++)); do
        if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
        sleep 1
    done
    docker exec "$container" pg_isready -h 127.0.0.1 -U postgres >/dev/null
    POSTGRES_INTERNAL_PORT=$(docker port "$container" 5432/tcp | awk -F: 'NR==1 {print $NF}')
    export POSTGRES_INTERNAL_PORT
fi

if command -v tern >/dev/null; then
    tern migrate --config db/tern.conf --migrations db/migrations
else
    go run github.com/jackc/tern/v2@v2.4.2 migrate --config db/tern.conf --migrations db/migrations
fi

go test -coverprofile="$temp/unit.out" ./...
PGPASSWORD="$POSTGRES_PASSWORD" FESTIVAL_TEST_DSN="host=$POSTGRES_HOST port=$POSTGRES_INTERNAL_PORT dbname=$POSTGRES_DB user=$POSTGRES_USER sslmode=disable" \
    go test -count=1 -run '^TestFestivalLifecycle$' -coverpkg=./pin_service/...,./gateway/handler/festival,./social_service/repository -coverprofile="$temp/festivals.out" ./pin_service
mkdir -p "$temp/bin"
go build -buildvcs=false -cover -covermode=atomic -o "$temp/bin/" ./cmd/...
python3 scripts/launch-integration.py "$temp" || {
    for log in "$temp"/*.log; do
        printf '\n%s\n' "${log##*/}"
        tail -n 25 "$log"
    done
    exit 1
}
go tool covdata textfmt -i="$temp/cov" -o="$temp/integration.out"
python3 scripts/merge-coverage.py coverage.out "$temp/unit.out" "$temp/integration.out" "$temp/festivals.out"

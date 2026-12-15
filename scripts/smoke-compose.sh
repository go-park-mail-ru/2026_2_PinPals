#!/usr/bin/env bash
set -euo pipefail

http_port=$(docker compose port nginx 80 | sed -n 's/.*:\([0-9][0-9]*\)$/\1/p' | head -n 1)
test -n "$http_port"
origin="http://127.0.0.1:$http_port"
curl -fsS --max-time 10 "$origin/healthz" | grep -q '"status":"ok"'
status=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "$origin/api/v1/notifications")
test "$status" = 401
status=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "$origin/api/v1/social/shares/AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
test "$status" = 404

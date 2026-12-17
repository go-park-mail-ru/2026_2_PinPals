#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
unset COMPOSE_FILE COMPOSE_PROJECT_NAME ROOT_PASS PIN_PASS DASH_PASS
mkdir -p results
if [[ ! -f .env ]];then
  (umask 077; for key in ROOT_PASS PIN_PASS DASH_PASS;do echo "$key=$(openssl rand -hex 20)";done >.env)
fi
source .env
dc(){ docker compose --env-file .env -p ppdz4lab -f compose.yml "$@"; }
sql(){ dc exec -T -u postgres db psql -X -U postgres -d pinpals -v ON_ERROR_STOP=1 "$@"; }
case "${1:-}" in
  status) dc ps -a;exit;;
  stop) dc stop;exit;;
  verify) sql <verify.sql;exit;;
  dashboard) dc up -d grafana;exit;;
  password) echo "$DASH_PASS";exit;;
  reset)
    [[ ${2:-} == ppdz4lab ]] || { echo 'Для удаления только тестовых томов: bash run.sh reset ppdz4lab';exit 1; }
    dc down -v;exit;;
  setup|full|read) ;;
  *) echo 'setup | full | read | status | verify | dashboard | password | stop | reset ppdz4lab';exit 1;;
esac
docker image inspect ppdz4app:lab >/dev/null
dc up -d --wait db
if [[ $(sql -Atc "select to_regclass('public.pin') is null") == t ]]; then
  sql -q -v migrator_password="$(openssl rand -hex 20)" -v auth_svc_password="$(openssl rand -hex 20)" \
    -v user_svc_password="$(openssl rand -hex 20)" -v pin_svc_password="$PIN_PASS" <../deploy/db/01_roles.sql
  sql -q -1 -c 'SET ROLE migrator' -f - <init.sql
  sql -q -1 -f - <seed.sql
  sql -q <../deploy/db/02_grants.sql
fi
dc up -d app prometheus
[[ $1 != setup ]] || exit 0
dir=$(date -u +%Y%m%dT%H%M%SZ)
out=results/$dir
mkdir "$out"
{ date -u; uname -sm; nproc; free -h; dc version; dc images; sql -c 'select version()'; } >"$out/host.txt"
runload(){
  date -u +"%FT%TZ $1 start" |tee -a "$out/times.txt"
  dc run --name ppdz4lab-load --rm --no-deps -T --user "$(id -u):$(id -g)" k6 run -q -e MODE="$1" -e OUT="/out/$dir/$1.json" \
    -e VUS=2 -e PAUSE=0.04 -e DURATION=90s /load.js 2>&1 |tee "$out/$1.log"
  date -u +"%FT%TZ $1 end" |tee -a "$out/times.txt"
}
sleep 10
if [[ $1 == full ]];then
  [[ $(sql -Atc 'select count(*) from pin') == 0 ]] || { echo 'База уже содержит пины. Для чтения — read.';exit 1; }
  sql -c 'select pg_stat_statements_reset()'
  runload post
  sql <stats.sql >"$out/write.txt"
fi
sql <verify.sql | tee "$out/count.txt"
[[ $(sql -Atc "select count(*) from pin where deleted_at is null and image_url like 'https://minio.local/perf/%'") == 100000 ]]
[[ $(sql -Atc 'select count(distinct pin_id) from pin_tag_relation') == 100000 ]]
sql -c 'ANALYZE pin' -f - <plan.sql >"$out/plan.txt"
sql -c 'select pg_stat_statements_reset()'
runload get
sql <stats.sql >"$out/read.txt"
if [[ $1 == full ]];then python3 report.py "$out";fi
echo "$out"

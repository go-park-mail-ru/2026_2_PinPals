# 2026_2_PinPals
Домашнее задание команды PinPals по БД

## Состав команды

- [Шерстеникин Никита](https://github.com/Sherstanoi)
- [Каргин Владимир](https://github.com/mrvova1)
- [Шевчук Диана](https://github.com/DinaShevchuk)
- [Бессолицын Александр](https://github.com/Sanken282)

## 0. Предположения и описание:

PostgreSQL 17 в Docker; Go + pgx/v5 (pgxpool), без ORM и билдеров.
Всё на одной виртуалке в одной docker-сети. Сервисы auth, user, pin, у каждого до 2 экземпляров.
Операции: чтение ленты и поиск тегов, создание пинов и досок, лайки, регистрация, soft delete.
Допустимое время ответа: чтение ≤ 300 мс, запись ≤ 500 мс, пик около 100 RPS.

| Метрика | PromQL | Единицы |
|---|---|---|
| CPU | `sum by (name) (rate(container_cpu_usage_seconds_total{name=~"pinpals-.*"}[30s])) * 100` | % одного ядра |
| RAM | `container_memory_working_set_bytes{name=~"pinpals-.*"}` | байты |
| Сеть вход | `sum by (name) (rate(container_network_receive_bytes_total{name=~"pinpals-.*"}[30s]))` | байт/с |
| Сеть выход | `sum by (name) (rate(container_network_transmit_bytes_total{name=~"pinpals-.*"}[30s]))` | байт/с |
| RPS | `sum(rate(app_http_requests_total[30s]))` | запросов/с |
| Пул БД | `app_db_pool_acquired_conns`, `app_db_pool_max_conns` | штуки |


# Работа с приложением(команды и выводы):

## 1. Запуск

Предварительно создайте .env на основе .env.example и заполните пароли

cd deploy
function Load-Env { Get-Content .env | Where-Object { $_ -match '^\s*[^#\s][^=]*=' } | ForEach-Object { $k, $v = $_ -split '=', 2; Set-Item "env:$($k.Trim())" $v.Trim() } }
Load-Env
function psql-admin { docker compose exec -T -u postgres postgres psql -U postgres -d pinpals @args }
function Load-Test($Count, $Parallel, $Url) {
    1..$Count | ForEach-Object -Parallel { curl.exe -s -o NUL -w "%{http_code}`n" $using:Url } -ThrottleLimit $Parallel | Group-Object | Select-Object Count, Name
}
docker compose up -d postgres
.\db\apply.ps1
docker compose up -d --build app cadvisor prometheus grafana
docker compose ps


## Проверка роей и запретов

### Запреты

docker compose exec -e "PGPASSWORD=$env:PIN_SVC_PASSWORD" postgres psql -U pin_svc -d pinpals -c "SELECT * FROM password"
docker compose exec -e "PGPASSWORD=$env:PIN_SVC_PASSWORD" postgres psql -U pin_svc -d pinpals -c "DELETE FROM pin"

ERROR:  permission denied for table password

То есть взаимодействия с паролями обычному пользователю ЗАПРЕЩЕНЫ

### проверка прав

psql-admin -c "SELECT rolname, rolsuper, rolcreaterole, rolcreatedb, rolconnlimit FROM pg_roles WHERE rolname IN ('migrator','auth_svc','user_svc','pin_svc')"
 rolname  | rolsuper | rolcreaterole | rolcreatedb | rolconnlimit
----------+----------+---------------+-------------+--------------
 migrator | f        | f             | f           |            3
 auth_svc | f        | f             | f           |           25
 user_svc | f        | f             | f           |           25
 pin_svc  | f        | f             | f           |           25

psql-admin -c "SELECT grantee, table_name, privilege_type FROM information_schema.role_table_grants WHERE grantee='pin_svc' ORDER BY 2,3"
 grantee |    table_name     | privilege_type
---------+-------------------+----------------
 pin_svc | desk              | INSERT
 pin_svc | desk              | SELECT
 pin_svc | desk              | UPDATE
 pin_svc | pin               | INSERT
 pin_svc | pin               | SELECT
 pin_svc | pin               | UPDATE
 pin_svc | pin_desk_relation | DELETE
 pin_svc | pin_desk_relation | INSERT
 pin_svc | pin_desk_relation | SELECT
 pin_svc | pin_like          | INSERT
 pin_svc | pin_like          | SELECT
 pin_svc | pin_tag_relation  | DELETE
 pin_svc | pin_tag_relation  | INSERT
 pin_svc | pin_tag_relation  | SELECT
 pin_svc | tag               | INSERT
 pin_svc | tag               | SELECT
 pin_svc | tag               | UPDATE

## Защита от инъекций

### базовая проверка работы с данными

curl.exe -s "localhost:8080/tags?prefix=ca"                                           # обычный ввод
[]
curl.exe -s -G localhost:8080/tags --data-urlencode "prefix=o'brien"                  # кавычка -> []
[]
curl.exe -s -G localhost:8080/tags --data-urlencode "prefix=x' OR '1'='1"             # [] (не «все теги»)
[]
curl.exe -s -G localhost:8080/tags --data-urlencode "prefix=x'; DROP TABLE tag; --"   # [] (таблица цела)
[]
curl.exe -s -G localhost:8080/tags --data-urlencode "prefix=%"                        # [] (% искался как символ)
[]
curl.exe -s -i ("localhost:8080/tags?prefix=" + ("a" * 60))                           # 400 (валидация)
HTTP/1.1 400 Bad Request
Content-Type: application/json
Date: Sat, 05 Dec 2026 21:44:09 GMT
Content-Length: 26

### Инъекции

Проверка рассчитана на чистый учебный стенд ДЗ 3 и существующего автора 1.
При повторе смените URL, поскольку поле уникально.

```powershell
@'
{"name":"it's \"q\"; DROP TABLE pin;--","image_url":"https://a.io/2.png"}
'@ | Set-Content -Encoding ascii body.json
curl.exe -s -i -X POST localhost:8080/pins -H "Content-Type: application/json" --data-binary "@body.json"
psql-admin -c "SELECT name FROM pin WHERE image_url='https://a.io/2.png'"
```

Контрольный ответ учебного приложения на PostgreSQL 17.12. ID и время зависят от запуска.

```text
HTTP/1.1 201 Created
{"ID":1,"CreatorID":1,"ImageURL":"https://a.io/2.png","Name":"it's \"q\"; DROP TABLE pin;--","Description":null,"CreatedAt":"2026-12-16T05:04:25.192993+03:00","UpdatedAt":"2026-12-16T05:04:25.192993+03:00","DeletedAt":null}
```

В SELECT ожидается одна строка с именем `it's "q"; DROP TABLE pin;--`. Значение передаётся параметром SQL. При другом результате проверьте тело JSON, уникальность ссылки, пользователя и версию приложения. Исторический ответ 400 на этом теле воспроизвести не удалось.

psql-admin -c "SELECT calls, query FROM pg_stat_statements WHERE query ILIKE '%FROM tag%'"
 calls |                          query
-------+----------------------------------------------------------
     1 | SELECT count(*) FROM tag
     5 | SELECT tag_id, name                                     +
       |         FROM tag                                        +
       |         WHERE lower(name) LIKE lower($1) || $3 ESCAPE $4+
       |         ORDER BY lower(name), tag_id                    +
       |         LIMIT $2


## 4. Пул, max_connections, сеть, pg_hba.conf

Плановая ёмкость для трёх сервисов по две реплики с пулом до 10 равна 3 × 2 × 10 = 60. На роль разрешено 25 подключений, включая запас 5. Итого 3 × 25 = 75. Для migrator выделены ещё 3. Из 100 слотов 3 зарезервированы суперпользователю. Остаётся 100 − 75 − 3 − 3 = 19 обычных слотов на мониторинг, диагностику и запас. Это бюджет, лимиты ролей не резервируют соединения. Учебный app запускает один пул pin_svc до 10. Число 100 выбрано по бюджету, оптимальность под нагрузкой не исследовалась.


psql-admin -c "SHOW max_connections" -c "SHOW listen_addresses" -c "SHOW superuser_reserved_connections"
--
 100

 listen_addresses
--
 *

 superuser_reserved_connections
--
 3

psql-admin -c "SELECT line_number, type, database, user_name, address, auth_method, error FROM pg_hba_file_rules"
 line_number | type  | database  |              user_name               |  address   |  auth_method  | error
-------------+-------+-----------+--------------------------------------+------------+---------------+-------
           3 | local | {all}     | {postgres}                           |            | peer          |
           5 | local | {pinpals} | {migrator,auth_svc,user_svc,pin_svc} |            | scram-sha-256 |
           7 | host  | {pinpals} | {auth_svc,user_svc,pin_svc}          | 172.28.0.0 | scram-sha-256 |
           9 | local | {all}     | {all}                                |            | reject        |
          10 | host  | {all}     | {all}                                | 0.0.0.0    | reject        |
          11 | host  | {all}     | {all}                                | ::         | reject        |

### В первом терминале введите:
while ($true) { psql-admin -tAc "SELECT application_name, state, count(*) FROM pg_stat_activity WHERE datname='pinpals' GROUP BY 1,2"; "--"; Start-Sleep 1 }

### В втором - проверка нагрузки одновременных операций
 function Load-Test($Count, $Parallel, $Url) {
>>     1..$Count | ForEach-Object -Parallel { curl.exe -s -o NUL -w "%{http_code}`n" $using:Url } -ThrottleLimit $Parallel | Group-Object | Select-Object Count, Name
>> }
>> Load-Test 60 30 "localhost:8080/debug/sleep?sec=1"
Count Name
----- ----
   60 200

### Изменение в первом терминале:

Было:
pin-service|idle|2
psql|active|1
--

Стало:
pin-service|active|10
psql|active|1
--

### В втором терминале: проверка перегрузки

Load-Test 60 60 "localhost:8080/debug/sleep?sec=2"

Count Name
----- ----
   20 200
   40 503

Первый терминал не упадёт, а продолжит выполнение

## Таймауты

curl.exe -s localhost:8080/healthz                          #
{"db_user":"pin_svc","lock_timeout":"1s","pool_acquired":0,"pool_idle":2,"pool_max":10,"pool_total":2,"statement_timeout":"3s"}

Measure-Command { curl.exe -s -i "localhost:8080/debug/sleep?sec=10" }
Через три секунды получаем отказ:
Days              : 0
Hours             : 0
Minutes           : 0
Seconds           : 3
Milliseconds      : 17
Ticks             : 30174163
TotalDays         : 3,49237997685185E-05
TotalHours        : 0,000838171194444444
TotalMinutes      : 0,0502902716666667
TotalSeconds      : 3,0174163
TotalMilliseconds : 3017,4163


### Команды выполняются в разных терминалах. Проверяется lock_timeout.

Терминал 1: держим блокировку строки 30 секунд
psql-admin -c "BEGIN; SELECT * FROM pin WHERE pin_id=1 FOR UPDATE; SELECT pg_sleep(30);"
BEGIN
 pin_id | creator_id |              image_url              | name | description |          created_at           |          updated_at           | deleted_at
--------+------------+-------------------------------------+------+-------------+-------------------------------+-------------------------------+------------
      1 |          1 | https://minio.local/p/lock-demo.png | cat  |             | 2026-12-05 22:55:38.902725+00 | 2026-12-05 22:55:38.902725+00 |
(1 row)

 pg_sleep

То есть пин остался после следующей команды

Терминал 2: через ~1 с ответ 409 "resource is busy"
curl.exe -s -i -X DELETE localhost:8080/pins/1
 curl.exe -s -i -X DELETE localhost:8080/pins/1
HTTP/1.1 409 Conflict
Content-Type: application/json
Retry-After: 1
Date: Sat, 05 Dec 2026 22:59:35 GMT
Content-Length: 42

{"error":"resource is busy, retry later"}

## Логи, pg_stat_statements, auto_explain, pgBadger

psql-admin -c "SELECT pg_stat_statements_reset()"
   pg_stat_statements_reset
 -------------------------------
 2026-12-05 23:13:10.023951+00

curl.exe -s "localhost:8080/debug/heavy?n=3000000"          # медленный запрос + план auto_explain
{"rows":1500000}

curl.exe -s -i "localhost:8080/debug/sleep?sec=10"          # ошибка statement timeout
HTTP/1.1 504 Gateway Timeout
Content-Type: application/json
Date: Sat, 05 Dec 2026 23:13:48 GMT
Content-Length: 32

{"error":"query took too long"}

psql-admin -c "SELECT * FROM no_such_table"                 # ошибка SQL
ERROR:  relation "no_such_table" does not exist
LINE 1: SELECT * FROM no_such_table
                      ^

### проверка логгирования:

docker compose exec postgres sh -c "ls -l /var/log/postgresql"
docker compose exec postgres sh -c "grep -E 'duration:|plan:|ERROR|still waiting' /var/log/postgresql/*.log | tail -n 40"
total 1656
-rw-r----- 1 postgres postgres   32215 Dec  5 21:24 postgresql-2026-12-05_212312.log
-rw-r----- 1 postgres postgres 1652816 Dec  5 23:14 postgresql-2026-12-05_212417.log
-rw-r----- 1 postgres postgres    1032 Dec  5 23:14 postgresql-2026-12-05_231427.log
/var/log/postgresql/postgresql-2026-12-05_212417.log:2026-12-05 22:16:14 UTC [8759]: user=pin_svc,db=pinpals,app=pin-service,client=172.28.0.6 ERROR:  canceling statement due to user request
/var/log/postgresql/postgresql-2026-12-05_212417.log:2026-12-05 22:16:14 UTC [8760]: user=pin_svc,db=pinpals,app=pin-service,client=172.28.0.6 ERROR:  canceling statement due to user request

psql-admin -c "SELECT calls, round(mean_exec_time::numeric,2) AS mean_ms, rows, left(query,70) AS query FROM pg_stat_statements WHERE query ~ 'pin|tag' ORDER BY calls DESC LIMIT 10"
psql-admin -c "SELECT pg_rotate_logfile()"                  # проверка ротации: появится новый файл лога
 calls | mean_ms | rows |                                 query
-------+---------+------+------------------------------------------------------------------------
     1 |  946.37 |    1 | SELECT count(*) FROM generate_series($2, $1::int) AS g JOIN pin AS p O
(1 row)

 pg_rotate_logfile
 -------------------
 t
(1 row)

## Мониторинг

### отчёт pgBadger

docker build -t pgbadger-local ./pgbadger
New-Item -ItemType Directory -Force reports | Out-Null
docker run --rm --entrypoint sh -v pinpals_pg_logs:/logs:ro -v "$((Get-Location).Path)\reports:/out" pgbadger-local -c "pgbadger -f stderr -p '%t [%p]: user=%u,db=%d,app=%a,client=%h ' -o /out/pgbadger.html /logs/*.log"
Start-Process reports\pgbadger.html

Открывается страничка с статой по запросам

### 8.5. Grafana и Prometheus

[Дашборд](deploy/monitoring/grafana/boards/pins.json) загружается из файлов через [provider](deploy/monitoring/grafana/provider.yml). На отдельном стенде ДЗ 3 после обновления Compose пересоздайте Grafana командой `docker compose up -d --force-recreate grafana` из deploy. Проверьте /d/pinpals-db/pins до и после `docker compose restart grafana`. Данные запрашиваются у Prometheus с UID pinpals-prom.

[Запись под нагрузкой](perf_test/local/post.png) · [Чтение под нагрузкой](perf_test/local/get.png) · [Отчёт ДЗ 4](perf_test/README.md)



Start-Process http://localhost:3000     # Grafana: admin / GRAFANA_PASSWORD из .env
Start-Process http://localhost:9090     # Prometheus (можно проверять запросы в Graph)

### нагрузка для демонстрации изменения метрик

Load-Test 2000 20 "localhost:8080/pins"

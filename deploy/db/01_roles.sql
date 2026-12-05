-- Запуск: psql -U postgres -d pinpals -v ON_ERROR_STOP=1 -v auth_svc_password=... -f 01_roles.sql
-- Пароли приходят из переменных psql (:'имя'), в репозитории их нет.

-- 1. Создаём роли, если их ещё нет (скрипт можно запускать повторно)
SELECT format('CREATE ROLE %I LOGIN', r)
FROM unnest(ARRAY['migrator','auth_svc','user_svc','pin_svc']) AS r
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r)
\gexec

-- 2. Атрибуты: никаких админских прав, пароль, лимит соединений роли
ALTER ROLE migrator WITH LOGIN PASSWORD :'migrator_password' NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT CONNECTION LIMIT 3;
ALTER ROLE auth_svc WITH LOGIN PASSWORD :'auth_svc_password' NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT CONNECTION LIMIT 25;
ALTER ROLE user_svc WITH LOGIN PASSWORD :'user_svc_password' NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT CONNECTION LIMIT 25;
ALTER ROLE pin_svc  WITH LOGIN PASSWORD :'pin_svc_password'  NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT CONNECTION LIMIT 25;

-- 3. Таймауты на уровне роли: применяются к КАЖДОМУ новому соединению этой роли (в т.ч. из пула)
ALTER ROLE auth_svc SET statement_timeout = '3s';
ALTER ROLE auth_svc SET lock_timeout = '1s';
ALTER ROLE auth_svc SET idle_in_transaction_session_timeout = '15s';
ALTER ROLE user_svc SET statement_timeout = '3s';
ALTER ROLE user_svc SET lock_timeout = '1s';
ALTER ROLE user_svc SET idle_in_transaction_session_timeout = '15s';
ALTER ROLE pin_svc  SET statement_timeout = '3s';
ALTER ROLE pin_svc  SET lock_timeout = '1s';
ALTER ROLE pin_svc  SET idle_in_transaction_session_timeout = '15s';
-- мигратору можно больше: DDL на больших таблицах идёт дольше
ALTER ROLE migrator SET statement_timeout = '5min';
ALTER ROLE migrator SET lock_timeout = '10s';

-- 4. База: владелец - migrator (он создаёт объекты), остальным подключаться можно только явно
ALTER DATABASE pinpals OWNER TO migrator;
REVOKE ALL ON DATABASE pinpals FROM PUBLIC;
GRANT CONNECT ON DATABASE pinpals TO migrator, auth_svc, user_svc, pin_svc;

-- 5. Расширение для статистики (требует суперпользователя, поэтому здесь, а не в миграциях)
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;

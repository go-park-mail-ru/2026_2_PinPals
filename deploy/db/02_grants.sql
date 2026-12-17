-- Запуск: psql -U postgres -d pinpals -v ON_ERROR_STOP=1 -f 02_grants.sql
-- Запускать ПОСЛЕ миграций и повторять после каждой миграции, которая добавляет таблицы.
-- Скрипт идемпотентный: сначала всё отзываем, потом выдаём ровно нужное.

REVOKE ALL ON ALL TABLES    IN SCHEMA public FROM auth_svc, user_svc, pin_svc;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM auth_svc, user_svc, pin_svc;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT  USAGE  ON SCHEMA public TO auth_svc, user_svc, pin_svc;

-- auth-service: регистрация (INSERT user+password) и вход (SELECT). RETURNING и JOIN требуют SELECT.
GRANT SELECT, INSERT ON "user", "password" TO auth_svc;

-- user-service: правка профиля и soft delete (это UPDATE), чтение. Своих INSERT/DELETE нет.
GRANT SELECT, UPDATE ON "user" TO user_svc;

-- pin-service (+ доски): пины/доски/теги создаём и правим (soft delete = UPDATE),
-- связи пин-тег и пин-доска добавляем и удаляем, лайки только ставим.
GRANT SELECT, INSERT, UPDATE ON pin, desk, tag               TO pin_svc;
GRANT SELECT, INSERT, DELETE ON pin_tag_relation, pin_desk_relation TO pin_svc;
GRANT SELECT, INSERT         ON pin_like                     TO pin_svc;

-- Последовательности: ключи объявлены GENERATED ... AS IDENTITY - для них отдельный GRANT на sequence не нужен.
-- Если появятся обычные serial/sequence: GRANT USAGE ON SEQUENCE <имя> TO <роль>;

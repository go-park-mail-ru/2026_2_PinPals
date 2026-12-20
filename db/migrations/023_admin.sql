-- Local demo credentials. Never elevate or overwrite an existing account.
WITH created AS (
    INSERT INTO "user" (name, user_tag, birth_date, is_admin)
    VALUES ('admin', 'admin', DATE '2000-01-01', true)
    ON CONFLICT (user_tag) DO NOTHING
    RETURNING user_id
)
INSERT INTO password (user_id, password_hash)
SELECT user_id, '$2a$12$jK0KdGJLBhKJxJ8wkDNtQ.H7I8.E.bXpfB2ZtRliCsf8kzKZRpct6' FROM created;

---- create above / drop below ----
-- Revoke only the unmodified seed account, retaining historical foreign keys.
UPDATE "user" u SET is_admin=false, deleted_at=now(), user_tag='retired_admin_' || u.user_id
FROM password p WHERE p.user_id=u.user_id AND u.user_tag='admin'
AND p.password_hash='$2a$12$jK0KdGJLBhKJxJ8wkDNtQ.H7I8.E.bXpfB2ZtRliCsf8kzKZRpct6';

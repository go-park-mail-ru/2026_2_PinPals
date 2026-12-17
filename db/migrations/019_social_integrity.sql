ALTER TABLE notification ADD COLUMN comment_id bigint REFERENCES pin_comment(comment_id) ON DELETE SET NULL;
DROP INDEX IF EXISTS social_share_active_idx;
CREATE INDEX social_share_owner_page_idx ON social_share(owner_id, share_id DESC);

CREATE FUNCTION notify_pin_comment() RETURNS trigger AS $$
BEGIN
    INSERT INTO notification(recipient_id,actor_id,notification_type,resource_type,resource_id,comment_id)
    SELECT p.creator_id,NEW.author_id,'pin_comment','pin',NEW.pin_id,NEW.comment_id
    FROM pin p JOIN "user" u ON u.user_id=p.creator_id AND u.deleted_at IS NULL
    WHERE p.pin_id=NEW.pin_id AND p.deleted_at IS NULL AND p.creator_id<>NEW.author_id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER trg_notify_pin_comment AFTER INSERT ON pin_comment
    FOR EACH ROW EXECUTE FUNCTION notify_pin_comment();

UPDATE notification SET resource_id=actor_id WHERE notification_type='follow' AND actor_id IS NOT NULL;

ALTER TABLE notification ADD COLUMN hidden boolean NOT NULL DEFAULT false;

-- Keep the earliest notification and preserve read status from any duplicate.
WITH ranked AS (
    SELECT notification_id,
           row_number() OVER events AS position,
           min(read_at) OVER (PARTITION BY recipient_id, actor_id, notification_type, resource_id) AS first_read
    FROM notification
    WHERE notification_type IN ('pin_like', 'follow')
    WINDOW events AS (PARTITION BY recipient_id, actor_id, notification_type, resource_id ORDER BY notification_id)
)
UPDATE notification n
SET hidden = r.position > 1, read_at = r.first_read
FROM ranked r WHERE n.notification_id = r.notification_id;

DELETE FROM notification WHERE hidden;

CREATE UNIQUE INDEX notification_action_unique
ON notification (recipient_id, actor_id, notification_type, resource_id)
WHERE notification_type IN ('pin_like', 'follow');

UPDATE notification n SET hidden = true, read_at = coalesce(read_at, now())
WHERE (n.notification_type = 'pin_like' AND NOT EXISTS (
    SELECT 1 FROM pin_like l WHERE l.pin_id = n.resource_id AND l.liker_id = n.actor_id
)) OR (n.notification_type = 'follow' AND NOT EXISTS (
    SELECT 1 FROM subscription s WHERE s.subscribee_id = n.recipient_id AND s.subscriber_id = n.actor_id
));

-- Reactivation restores the original entry without another unread alert.
CREATE OR REPLACE FUNCTION notify_pin_like() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        UPDATE notification SET hidden = true, read_at = coalesce(read_at, now())
        WHERE notification_type = 'pin_like' AND actor_id = OLD.liker_id AND resource_id = OLD.pin_id
          AND recipient_id = (SELECT creator_id FROM pin WHERE pin_id = OLD.pin_id);
        RETURN OLD;
    END IF;
    INSERT INTO notification(recipient_id, actor_id, notification_type, resource_type, resource_id)
    SELECT creator_id, NEW.liker_id, 'pin_like', 'pin', NEW.pin_id
    FROM pin WHERE pin_id = NEW.pin_id AND deleted_at IS NULL AND creator_id <> NEW.liker_id
    ON CONFLICT (recipient_id, actor_id, notification_type, resource_id)
        WHERE notification_type IN ('pin_like', 'follow')
    DO UPDATE SET hidden = false,
                  created_at = statement_timestamp(),
                  read_at = statement_timestamp()
    WHERE notification.hidden;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION notify_follow() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        UPDATE notification SET hidden = true, read_at = coalesce(read_at, now())
        WHERE notification_type = 'follow' AND recipient_id = OLD.subscribee_id
          AND actor_id = OLD.subscriber_id AND resource_id = OLD.subscriber_id;
        RETURN OLD;
    END IF;
    INSERT INTO notification(recipient_id, actor_id, notification_type, resource_type, resource_id)
    VALUES (NEW.subscribee_id, NEW.subscriber_id, 'follow', 'user', NEW.subscriber_id)
    ON CONFLICT (recipient_id, actor_id, notification_type, resource_id)
        WHERE notification_type IN ('pin_like', 'follow')
    DO UPDATE SET hidden = false,
                  created_at = statement_timestamp(),
                  read_at = statement_timestamp()
    WHERE notification.hidden;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_hide_pin_like AFTER DELETE ON pin_like
    FOR EACH ROW EXECUTE FUNCTION notify_pin_like();
CREATE TRIGGER trg_hide_follow AFTER DELETE ON subscription
    FOR EACH ROW EXECUTE FUNCTION notify_follow();

---- create above / drop below ----
DROP TRIGGER trg_hide_pin_like ON pin_like;
DROP TRIGGER trg_hide_follow ON subscription;
DROP INDEX notification_action_unique;
ALTER TABLE notification DROP COLUMN hidden;

CREATE OR REPLACE FUNCTION notify_pin_like() RETURNS trigger AS $$
DECLARE recipient integer;
BEGIN
    SELECT creator_id INTO recipient FROM pin WHERE pin_id = NEW.pin_id AND deleted_at IS NULL;
    IF recipient IS NOT NULL AND recipient <> NEW.liker_id THEN
        INSERT INTO notification(recipient_id, actor_id, notification_type, resource_type, resource_id)
        VALUES (recipient, NEW.liker_id, 'pin_like', 'pin', NEW.pin_id);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE OR REPLACE FUNCTION notify_follow() RETURNS trigger AS $$
BEGIN
    INSERT INTO notification(recipient_id,actor_id,notification_type,resource_type,resource_id)
    VALUES (NEW.subscribee_id,NEW.subscriber_id,'follow','user',NEW.subscribee_id);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
UPDATE notification SET resource_id=recipient_id WHERE notification_type='follow';
DROP TRIGGER trg_notify_pin_comment ON pin_comment;
DROP FUNCTION notify_pin_comment();
DROP INDEX social_share_owner_page_idx;
CREATE INDEX social_share_active_idx ON social_share(token_hash) WHERE revoked_at IS NULL;
ALTER TABLE notification DROP COLUMN comment_id;

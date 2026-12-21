ALTER TABLE pin_comment ADD COLUMN parent_id bigint REFERENCES pin_comment(comment_id) ON DELETE SET NULL;
CREATE INDEX comment_parent_idx ON pin_comment(parent_id) WHERE parent_id IS NOT NULL;
ALTER TABLE notification DROP CONSTRAINT notification_notification_type_check;
ALTER TABLE notification ADD CONSTRAINT notification_notification_type_check
    CHECK (notification_type IN ('pin_like','follow','pin_comment','new_pin'));

CREATE FUNCTION notify_new_pin() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.deleted_at IS NOT NULL THEN
        UPDATE notification SET hidden=true WHERE resource_type='pin' AND resource_id=NEW.pin_id AND notification_type='new_pin';
    ELSIF TG_OP='INSERT' THEN
        INSERT INTO notification(recipient_id,actor_id,notification_type,resource_type,resource_id)
        SELECT s.subscriber_id,NEW.creator_id,'new_pin','pin',NEW.pin_id
        FROM subscription s JOIN "user" u ON u.user_id=s.subscriber_id
        WHERE s.subscribee_id=NEW.creator_id AND s.subscriber_id<>NEW.creator_id AND u.deleted_at IS NULL;
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER new_pin AFTER INSERT OR UPDATE OF deleted_at ON pin
    FOR EACH ROW EXECUTE FUNCTION notify_new_pin();

CREATE FUNCTION publish_notification() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT NEW.hidden AND (TG_OP='INSERT' OR OLD.hidden) THEN
        PERFORM pg_notify('social_events', NEW.recipient_id::text || ':' || NEW.notification_id::text);
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER social_events AFTER INSERT OR UPDATE OF hidden ON notification
    FOR EACH ROW EXECUTE FUNCTION publish_notification();

---- create above / drop below ----
DROP TRIGGER social_events ON notification;
DROP FUNCTION publish_notification();
DROP TRIGGER new_pin ON pin;
DROP FUNCTION notify_new_pin();
DELETE FROM notification WHERE notification_type='new_pin';
ALTER TABLE notification DROP CONSTRAINT notification_notification_type_check;
ALTER TABLE notification ADD CONSTRAINT notification_notification_type_check
    CHECK (notification_type IN ('pin_like','follow','pin_comment'));
ALTER TABLE pin_comment DROP COLUMN parent_id;

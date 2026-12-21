CREATE TABLE chat_read (
    chat_id integer REFERENCES chat ON DELETE CASCADE,
    user_id integer REFERENCES "user" ON DELETE CASCADE,
    last_message_id integer NOT NULL CHECK (last_message_id >= 0),
    PRIMARY KEY (chat_id,user_id)
);
CREATE INDEX chat_unread_idx ON chat_message(chat_id,author_id,message_id) WHERE NOT deleted;

CREATE FUNCTION publish_chat_message() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('chat_events', recipient::text || ':' || NEW.message_id::text)
    FROM (SELECT unnest(ARRAY[user_a_id,user_b_id]) AS recipient FROM chat
          WHERE chat_id=NEW.chat_id AND NOT deleted) participants;
    RETURN NEW;
END;
$$;
CREATE TRIGGER chat_events AFTER INSERT OR UPDATE OF deleted ON chat_message
    FOR EACH ROW EXECUTE FUNCTION publish_chat_message();

---- create above / drop below ----
DROP TRIGGER chat_events ON chat_message;
DROP FUNCTION publish_chat_message();
DROP INDEX chat_unread_idx;
DROP TABLE chat_read;

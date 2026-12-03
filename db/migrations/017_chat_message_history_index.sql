-- Write your migrate up statements here

CREATE INDEX IF NOT EXISTS idx_chat_message_chat_history
    ON chat_message (chat_id, message_id DESC);

---- create above / drop below ----

-- Write your migrate down statements here.
DROP INDEX IF EXISTS idx_chat_message_chat_history;

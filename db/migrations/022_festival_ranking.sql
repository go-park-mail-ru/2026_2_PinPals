CREATE INDEX festival_entry_by_pin ON festival_entry(pin_id,festival_id);
-- Equal scores and submission times are resolved by the best pin, independent of user IDs.
CREATE OR REPLACE VIEW festival_ranking AS
WITH scored AS (
    SELECT *,sum(votes) OVER authors AS total,min(submitted_at) OVER authors AS first_entry,
           row_number() OVER (PARTITION BY festival_id,author_id ORDER BY votes DESC,submitted_at,pin_id) AS choice
    FROM festival_pins
    WINDOW authors AS (PARTITION BY festival_id,author_id)
)
SELECT festival_id,author_id,
       row_number() OVER (PARTITION BY festival_id ORDER BY total DESC,first_entry,pin_id) AS place,
       total::bigint AS votes,pin_id AS best_id,author,avatar_url
FROM scored WHERE choice=1;

---- create above / drop below ----
DROP INDEX festival_entry_by_pin;
CREATE OR REPLACE VIEW festival_ranking AS
WITH scored AS (
    SELECT *,sum(votes) OVER authors AS total,min(submitted_at) OVER authors AS first_entry,
           row_number() OVER (PARTITION BY festival_id,author_id ORDER BY votes DESC,submitted_at,pin_id) AS choice
    FROM festival_pins
    WINDOW authors AS (PARTITION BY festival_id,author_id)
)
SELECT festival_id,author_id,
       row_number() OVER (PARTITION BY festival_id ORDER BY total DESC,first_entry,author_id) AS place,
       total::bigint AS votes,pin_id AS best_id,author,avatar_url
FROM scored WHERE choice=1;


ALTER TABLE "user" ADD COLUMN is_admin boolean NOT NULL DEFAULT false;

CREATE TABLE festival (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 120),
    description text NOT NULL DEFAULT '' CHECK (length(description)<=2000),
    admin_id integer NOT NULL REFERENCES "user",
    created_at timestamptz NOT NULL DEFAULT now(),
    ends_at timestamptz NOT NULL CHECK (ends_at>created_at),
    closed_at timestamptz
);
CREATE INDEX festival_due ON festival(ends_at) WHERE closed_at IS NULL;

CREATE TABLE festival_entry (
    festival_id integer REFERENCES festival,
    pin_id integer REFERENCES pin,
    author_id integer NOT NULL REFERENCES "user",
    submitted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (festival_id,pin_id)
);
CREATE INDEX festival_author ON festival_entry(festival_id,author_id);
CREATE TABLE festival_vote (
    festival_id integer,
    pin_id integer,
    voter_id integer REFERENCES "user",
    PRIMARY KEY (festival_id,pin_id,voter_id),
    FOREIGN KEY (festival_id,pin_id) REFERENCES festival_entry
);
CREATE INDEX IF NOT EXISTS festival_pin_likes ON pin_like(pin_id);

-- Store the final counts independently of subsequent edits and ordinary likes.
CREATE TABLE festival_snapshot (
    festival_id integer, pin_id integer, author_id integer NOT NULL,
    submitted_at timestamptz NOT NULL, name text NOT NULL, image_url text NOT NULL,
    author text NOT NULL, avatar_url text NOT NULL, likes bigint NOT NULL, votes bigint NOT NULL,
    PRIMARY KEY (festival_id,pin_id),
    FOREIGN KEY (festival_id,pin_id) REFERENCES festival_entry
);
CREATE VIEW festival_pins AS
SELECT e.festival_id,e.pin_id,e.author_id,e.submitted_at,p.name,p.image_url,
       u.name AS author,coalesce(u.avatar_url,'') AS avatar_url,
       (SELECT count(*) FROM pin_like l WHERE l.pin_id=e.pin_id) AS likes,
       (SELECT count(*) FROM festival_vote v WHERE v.festival_id=e.festival_id AND v.pin_id=e.pin_id) AS votes
FROM festival_entry e JOIN festival f ON f.id=e.festival_id
JOIN pin p USING(pin_id) JOIN "user" u ON u.user_id=e.author_id
WHERE f.closed_at IS NULL AND p.deleted_at IS NULL AND u.deleted_at IS NULL
UNION ALL
SELECT s.* FROM festival_snapshot s JOIN pin p USING(pin_id)
WHERE p.deleted_at IS NULL AND p.image_url=s.image_url;

-- A unique settlement per author is also the immutable coin ledger.
CREATE TABLE festival_result (
    festival_id integer REFERENCES festival, author_id integer REFERENCES "user",
    place bigint NOT NULL, votes bigint NOT NULL, best_id integer NOT NULL,
    author text NOT NULL, avatar_url text NOT NULL,
    reward bigint GENERATED ALWAYS AS (greatest(26-place,0)) STORED,
    PRIMARY KEY(festival_id,author_id), UNIQUE(festival_id,place)
);
CREATE INDEX festival_rewards ON festival_result(author_id);
CREATE VIEW festival_ranking AS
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

CREATE FUNCTION settle_festival(fid integer, force_close boolean) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    PERFORM 1 FROM festival WHERE id=fid AND closed_at IS NULL
        AND (force_close OR ends_at<=clock_timestamp()) FOR UPDATE;
    IF NOT FOUND THEN RETURN; END IF;
    INSERT INTO festival_snapshot SELECT * FROM festival_pins WHERE festival_id=fid;
    UPDATE festival SET closed_at=least(clock_timestamp(),ends_at) WHERE id=fid;
    INSERT INTO festival_result(festival_id,author_id,place,votes,best_id,author,avatar_url)
        SELECT * FROM festival_ranking WHERE festival_id=fid;
END;
$$;

---- create above / drop below ----
DROP FUNCTION settle_festival(integer,boolean);
DROP VIEW festival_ranking;
DROP TABLE festival_result;
DROP VIEW festival_pins;
DROP TABLE festival_snapshot,festival_vote,festival_entry,festival;
DROP INDEX festival_pin_likes;
ALTER TABLE "user" DROP COLUMN is_admin;

CREATE VIEW desk_cards AS
SELECT d.*,
    (SELECT count(*) FROM pin_desk_relation r JOIN pin p USING(pin_id)
     WHERE r.desk_id=d.desk_id AND p.deleted_at IS NULL) AS pins_count,
    ARRAY(SELECT p.image_url FROM pin_desk_relation r JOIN pin p USING(pin_id)
          WHERE r.desk_id=d.desk_id AND p.deleted_at IS NULL
          ORDER BY r.created_at,p.pin_id LIMIT 3) AS preview_images
FROM desk d;

---- create above / drop below ----
DROP VIEW desk_cards;

SELECT count(*) pins,count(distinct image_url) urls,count(distinct creator_id) authors,
 count(*) filter(where deleted_at is null) active FROM pin;
SELECT count(*) tags FROM tag;
SELECT count(*) links,count(distinct pin_id) linked_pins FROM pin_tag_relation;

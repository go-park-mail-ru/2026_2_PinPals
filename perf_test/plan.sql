EXPLAIN (ANALYZE, BUFFERS)
SELECT pin_id,creator_id,image_url,name,description,created_at,updated_at,deleted_at
FROM pin WHERE deleted_at IS NULL ORDER BY created_at DESC,pin_id DESC LIMIT 21;

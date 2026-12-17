SELECT calls,round(total_exec_time::numeric,2) total_ms,round(mean_exec_time::numeric,3) mean_ms,
 rows,shared_blks_hit,shared_blks_read,wal_bytes,left(regexp_replace(trim(query),'[[:space:]]+',' ','g'),110) sql
FROM pg_stat_statements WHERE userid='pin_svc'::regrole ORDER BY total_exec_time DESC LIMIT 12;

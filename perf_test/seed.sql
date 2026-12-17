INSERT INTO "user" (name,user_tag,birth_date)
SELECT 'Автор '||i,'perf_'||i,DATE '1998-01-01'+i FROM generate_series(1,100) i;

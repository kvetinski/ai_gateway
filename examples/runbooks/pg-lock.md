# PostgreSQL blocked transactions

Identify the blocking sessions with `pg_blocking_pids` and check transaction age in `pg_stat_activity`. Ask the owning service to commit or roll back long transactions. Verify lock waits disappear.

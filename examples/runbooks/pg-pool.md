# PostgreSQL connection exhaustion

Check `pg_stat_activity` grouped by application and state. Compare each pool size times replica count against max_connections. Reduce idle connections and fix transactions left open. Confirm new connections succeed and wait times fall.

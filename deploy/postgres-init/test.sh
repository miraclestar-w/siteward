#!/bin/sh
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  --set=database="$POSTGRES_DB" --set=marker="siteward:test:$TEST_PG_MARKER" <<'SQL'
COMMENT ON DATABASE :"database" IS :'marker';
SQL

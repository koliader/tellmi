#!/bin/sh
# Runs once, on an empty data volume (postgres image /docker-entrypoint-initdb.d).
# POSTGRES_DB creates tellmi_users; the posts service needs a second database.
set -e
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres \
  -c "CREATE DATABASE tellmi_posts OWNER \"$POSTGRES_USER\""

#!/bin/sh
set -eu

psql --set ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
	--set store_password="$STORE_DB_PASSWORD" --set build_password="$BUILD_DB_PASSWORD" <<'SQL'
CREATE ROLE store_user LOGIN PASSWORD :'store_password';
CREATE ROLE build_user LOGIN PASSWORD :'build_password';
CREATE DATABASE store_db OWNER store_user;
CREATE DATABASE build_db OWNER build_user;
REVOKE CONNECT ON DATABASE store_db FROM PUBLIC;
REVOKE CONNECT ON DATABASE build_db FROM PUBLIC;
GRANT CONNECT ON DATABASE store_db TO store_user;
GRANT CONNECT ON DATABASE build_db TO build_user;
SQL

#!/bin/sh
# Отдельная база для интеграционных тестов: они очищают таблицы и не должны трогать рабочую базу.
set -eu

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<EOSQL
CREATE DATABASE "$POSTGRES_TEST_DB";
EOSQL

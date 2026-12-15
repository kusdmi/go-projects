-- +goose Up
-- Версия данных пользователя входит в ключи кеша. Она растёт в той же транзакции,
-- что и запись трат или бюджета, поэтому после COMMIT старые ключи больше не читаются.
CREATE TABLE cache_versions (
    user_id BIGINT PRIMARY KEY,
    version BIGINT NOT NULL
);

-- +goose Down
DROP TABLE cache_versions;

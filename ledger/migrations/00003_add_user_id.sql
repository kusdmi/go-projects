-- +goose Up
-- В таблицах уже могут быть строки, поэтому user_id добавляем с временным default.
-- Старые строки получают user_id = 0: такого пользователя нет, и эти данные никому не видны.
ALTER TABLE budgets ADD COLUMN user_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE budgets ALTER COLUMN user_id DROP DEFAULT;

ALTER TABLE expenses ADD COLUMN user_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE expenses ALTER COLUMN user_id DROP DEFAULT;

ALTER TABLE expenses ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT now();

ALTER TABLE budgets DROP CONSTRAINT budgets_category_key;
ALTER TABLE budgets ADD CONSTRAINT budgets_user_category_key UNIQUE (user_id, category);

-- Приложение не пропускало amount <= 0. Если такие строки всё же есть, миграция упадёт
-- и откатится целиком, данные не изменятся.
ALTER TABLE expenses DROP CONSTRAINT expenses_amount_check;
ALTER TABLE expenses ADD CONSTRAINT expenses_amount_check CHECK (amount > 0);

DROP INDEX idx_expenses_category_date;
CREATE INDEX idx_expenses_user_category_date ON expenses (user_id, category, date);
CREATE INDEX idx_expenses_user_date ON expenses (user_id, date);

-- +goose Down
DROP INDEX idx_expenses_user_date;
DROP INDEX idx_expenses_user_category_date;
CREATE INDEX idx_expenses_category_date ON expenses (category, date);

ALTER TABLE expenses DROP CONSTRAINT expenses_amount_check;
ALTER TABLE expenses ADD CONSTRAINT expenses_amount_check CHECK (amount <> 0);

-- Упадёт, если у разных пользователей уже есть бюджеты с одинаковой категорией:
-- такую схему без потери данных не вернуть.
ALTER TABLE budgets DROP CONSTRAINT budgets_user_category_key;
ALTER TABLE budgets ADD CONSTRAINT budgets_category_key UNIQUE (category);

ALTER TABLE expenses DROP COLUMN created_at;
ALTER TABLE expenses DROP COLUMN user_id;
ALTER TABLE budgets DROP COLUMN user_id;

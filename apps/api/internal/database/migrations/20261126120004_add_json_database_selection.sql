-- +goose Up
ALTER TABLE connections ADD COLUMN selected_databases_json TEXT;

-- +goose Down
ALTER TABLE connections DROP COLUMN selected_databases_json;

ALTER TABLE products ADD COLUMN deleted_at timestamptz;

CREATE INDEX products_active_id_idx ON products (id DESC) WHERE deleted_at IS NULL;

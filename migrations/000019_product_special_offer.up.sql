ALTER TABLE products ADD COLUMN is_special_offer boolean NOT NULL DEFAULT false;

CREATE INDEX products_public_special_offer_idx
    ON products (created_at DESC, id DESC)
    WHERE is_special_offer AND status = 'published' AND deleted_at IS NULL;

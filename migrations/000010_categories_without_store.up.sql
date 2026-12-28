ALTER TABLE product_categories
    DROP CONSTRAINT product_categories_store_id_parent_id_fkey;

ALTER TABLE product_categories
    DROP COLUMN store_id,
    ADD CONSTRAINT product_categories_slug_key UNIQUE (slug),
    ADD CONSTRAINT product_categories_parent_id_fkey
        FOREIGN KEY (parent_id) REFERENCES product_categories (id);

CREATE INDEX product_categories_parent_idx ON product_categories (parent_id);

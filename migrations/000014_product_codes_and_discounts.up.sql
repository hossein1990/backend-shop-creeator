ALTER TABLE products
    ADD COLUMN code varchar(120),
    ADD COLUMN discount_value bigint NOT NULL DEFAULT 0,
    ADD COLUMN discount_type smallint NOT NULL DEFAULT 0;

UPDATE products SET code = 'P-' || id::text;

ALTER TABLE products
    ALTER COLUMN code SET NOT NULL,
    ADD CONSTRAINT products_code_check CHECK (btrim(code) <> ''),
    ADD CONSTRAINT products_discount_check CHECK (
        discount_type IN (0, 1)
        AND discount_value >= 0
        AND (discount_type = 0 OR discount_value <= 100)
    );

CREATE UNIQUE INDEX products_code_unique_idx ON products (lower(code));

CREATE TABLE products (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name varchar(200) NOT NULL CHECK (btrim(name) <> ''),
    slug varchar(200) NOT NULL UNIQUE CHECK (btrim(slug) <> ''),
    description text NOT NULL DEFAULT '',
    brand_id bigint REFERENCES brands(id),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    sale_price_amount bigint CHECK (sale_price_amount >= 0),
    attribute_id text CHECK (attribute_id ~ '^[1-9][0-9]*(,[1-9][0-9]*)*$'),
    related_product_ids jsonb NOT NULL DEFAULT '[]' CHECK (
        jsonb_typeof(related_product_ids) = 'array'
        AND NOT jsonb_path_exists(related_product_ids, '$[*] ? (@.type() != "number" || @ < 1 || @ != @.floor())')
    ),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE product_category_assignments (
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    category_id bigint NOT NULL REFERENCES product_categories(id),
    PRIMARY KEY (product_id, category_id)
);
CREATE INDEX product_category_assignments_category_idx ON product_category_assignments (category_id, product_id);

CREATE TABLE product_variants (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    sku varchar(120) UNIQUE CHECK (btrim(sku) <> ''),
    price_amount bigint NOT NULL CHECK (price_amount >= 0),
    sale_price_amount bigint CHECK (sale_price_amount >= 0 AND sale_price_amount < price_amount),
    stock_quantity integer NOT NULL DEFAULT 0 CHECK (stock_quantity >= 0),
    is_active boolean NOT NULL DEFAULT true,
    combination_key text NOT NULL DEFAULT '',
    UNIQUE (product_id, combination_key),
    UNIQUE (product_id, id)
);

ALTER TABLE product_attribute_values ADD CONSTRAINT product_attribute_values_attribute_id_key UNIQUE (attribute_id, id);
CREATE TABLE product_variant_values (
    variant_id bigint NOT NULL REFERENCES product_variants(id) ON DELETE CASCADE,
    attribute_id bigint NOT NULL,
    attribute_value_id bigint NOT NULL,
    PRIMARY KEY (variant_id, attribute_id),
    FOREIGN KEY (attribute_id, attribute_value_id) REFERENCES product_attribute_values(attribute_id, id)
);

CREATE TABLE product_images (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    variant_id bigint,
    image_path text NOT NULL CHECK (btrim(image_path) <> ''),
    alt_text text NOT NULL DEFAULT '',
    sort_order integer NOT NULL DEFAULT 0 CHECK (sort_order >= 0),
    FOREIGN KEY (product_id, variant_id) REFERENCES product_variants(product_id, id) ON DELETE CASCADE
);
CREATE INDEX product_images_product_idx ON product_images (product_id, sort_order, id);

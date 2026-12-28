CREATE TABLE product_categories (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    store_id uuid NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    parent_id bigint,
    name varchar(120) NOT NULL CHECK (btrim(name) <> ''),
    slug varchar(120) NOT NULL CHECK (btrim(slug) <> ''),
    description text NOT NULL DEFAULT '',
    image_url text,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (store_id, id),
    UNIQUE (store_id, slug),
    CHECK (parent_id IS NULL OR parent_id <> id),
    FOREIGN KEY (store_id, parent_id) REFERENCES product_categories (store_id, id)
);

CREATE INDEX product_categories_parent_idx ON product_categories (store_id, parent_id);

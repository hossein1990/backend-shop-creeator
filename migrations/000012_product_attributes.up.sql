CREATE TABLE product_attributes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name varchar(120) NOT NULL UNIQUE CHECK (btrim(name) <> ''),
    sort_order integer NOT NULL DEFAULT 0 CHECK (sort_order >= 0)
);

CREATE TABLE product_attribute_values (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    attribute_id bigint NOT NULL REFERENCES product_attributes(id),
    value jsonb NOT NULL,
    sort_order integer NOT NULL DEFAULT 0 CHECK (sort_order >= 0),
    CONSTRAINT product_attribute_value_shape CHECK (
        jsonb_typeof(value) = 'object'
        AND value ?& ARRAY['value', 'color']
        AND jsonb_typeof(value->'value') = 'string'
        AND char_length(btrim(value->>'value')) BETWEEN 1 AND 120
        AND (
            value->'color' = 'null'::jsonb
            OR (jsonb_typeof(value->'color') = 'string' AND value->>'color' ~ '^#[0-9A-Fa-f]{6}$')
        )
    )
);

CREATE UNIQUE INDEX product_attribute_values_unique_label
    ON product_attribute_values (attribute_id, (value->>'value'));

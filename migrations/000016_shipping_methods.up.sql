CREATE TABLE shipping_methods (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name varchar(120) NOT NULL CHECK (btrim(name) <> ''),
    sort_order integer NOT NULL DEFAULT 0 CHECK (sort_order >= 0),
    cost_amount bigint NOT NULL DEFAULT 0 CHECK (cost_amount >= 0),
    description text NOT NULL DEFAULT '',
    is_active boolean NOT NULL DEFAULT true,
    icon varchar(80) CHECK (icon ~ '^[a-z][a-z0-9-]*$')
);

CREATE TABLE stores (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug text NOT NULL UNIQUE,
    name text NOT NULL,
    status text NOT NULL DEFAULT 'draft',
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT stores_slug_format CHECK (
        char_length(slug) BETWEEN 1 AND 63
        AND slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'
    ),
    CONSTRAINT stores_name_present CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    CONSTRAINT stores_status_valid CHECK (status IN ('draft', 'active', 'suspended'))
);

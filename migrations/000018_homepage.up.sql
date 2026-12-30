CREATE TABLE homepage_layouts (
    id smallint PRIMARY KEY CHECK (id = 1),
    draft_sections jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(draft_sections) = 'array'),
    published_sections jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(published_sections) = 'array'),
    updated_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);
INSERT INTO homepage_layouts (id) VALUES (1);

CREATE TABLE homepage_media (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    content_type text NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg')),
    content bytea NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 1048576)
);

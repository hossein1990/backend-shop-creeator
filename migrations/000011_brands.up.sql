CREATE TABLE brands (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name_fa varchar(120) NOT NULL CHECK (btrim(name_fa) <> ''),
    name_en varchar(120),
    slug varchar(120) NOT NULL UNIQUE CHECK (btrim(slug) <> ''),
    logo_text varchar(40),
    description text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

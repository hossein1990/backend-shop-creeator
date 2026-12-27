CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name text NOT NULL,
    mobile text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_name_valid CHECK (char_length(btrim(full_name)) BETWEEN 1 AND 120),
    CONSTRAINT users_mobile_valid CHECK (mobile ~ '^[+][1-9][0-9]{1,14}$')
);

ALTER TABLE users
    ADD COLUMN password_hash text,
    ADD COLUMN activation_code_hash text,
    ADD COLUMN activation_code_expires_at timestamptz,
    ADD COLUMN type_user text NOT NULL DEFAULT 'user',
    ADD COLUMN active boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT users_type_valid CHECK (type_user IN ('user', 'admin')),
    ADD CONSTRAINT users_activation_fields_paired CHECK (
        (activation_code_hash IS NULL) = (activation_code_expires_at IS NULL)
    );

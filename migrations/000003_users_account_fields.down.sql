ALTER TABLE users
    DROP CONSTRAINT users_activation_fields_paired,
    DROP CONSTRAINT users_type_valid,
    DROP COLUMN active,
    DROP COLUMN type_user,
    DROP COLUMN activation_code_expires_at,
    DROP COLUMN activation_code_hash,
    DROP COLUMN password_hash;

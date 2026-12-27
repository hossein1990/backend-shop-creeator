ALTER TABLE users
    DROP CONSTRAINT users_type_valid,
    ALTER COLUMN user_type DROP DEFAULT;

ALTER TABLE users RENAME COLUMN user_type TO type_user;

ALTER TABLE users
    ALTER COLUMN type_user TYPE text USING (CASE type_user WHEN 1 THEN 'admin' ELSE 'user' END),
    ALTER COLUMN type_user SET DEFAULT 'user',
    ADD CONSTRAINT users_type_valid CHECK (type_user IN ('user', 'admin'));

ALTER TABLE users
    DROP CONSTRAINT users_type_valid,
    ALTER COLUMN type_user DROP DEFAULT;

ALTER TABLE users RENAME COLUMN type_user TO user_type;

ALTER TABLE users
    ALTER COLUMN user_type TYPE smallint USING (CASE user_type WHEN 'admin' THEN 1 ELSE 0 END),
    ALTER COLUMN user_type SET DEFAULT 0,
    ADD CONSTRAINT users_type_valid CHECK (user_type IN (0, 1));

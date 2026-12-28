ALTER TABLE users ADD COLUMN numeric_id bigint GENERATED ALWAYS AS IDENTITY;
ALTER TABLE user_sessions ADD COLUMN numeric_user_id bigint;
ALTER TABLE user_addresses ADD COLUMN numeric_user_id bigint;

UPDATE user_sessions AS session
SET numeric_user_id = account.numeric_id
FROM users AS account WHERE session.user_id = account.id;

UPDATE user_addresses AS address
SET numeric_user_id = account.numeric_id
FROM users AS account WHERE address.user_id = account.id;

ALTER TABLE user_sessions ALTER COLUMN numeric_user_id SET NOT NULL;
ALTER TABLE user_addresses ALTER COLUMN numeric_user_id SET NOT NULL;

ALTER TABLE user_sessions DROP COLUMN user_id;
ALTER TABLE user_addresses DROP COLUMN user_id;
ALTER TABLE users DROP COLUMN id;
ALTER TABLE users RENAME COLUMN numeric_id TO id;
ALTER TABLE users ADD PRIMARY KEY (id);

ALTER TABLE user_sessions RENAME COLUMN numeric_user_id TO user_id;
ALTER TABLE user_sessions ADD CONSTRAINT user_sessions_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
CREATE INDEX user_sessions_user_id_idx ON user_sessions (user_id);

ALTER TABLE user_addresses RENAME COLUMN numeric_user_id TO user_id;
ALTER TABLE user_addresses ADD CONSTRAINT user_addresses_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
CREATE INDEX user_addresses_owner_idx
    ON user_addresses (user_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX user_addresses_one_default_idx
    ON user_addresses (user_id) WHERE is_default;

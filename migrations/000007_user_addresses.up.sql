CREATE TABLE user_addresses (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    recipient_name varchar(120) NOT NULL CHECK (btrim(recipient_name) <> ''),
    recipient_mobile varchar(16) NOT NULL CHECK (recipient_mobile ~ '^[+][1-9][0-9]{1,14}$'),
    province varchar(100) NOT NULL CHECK (btrim(province) <> ''),
    city varchar(100) NOT NULL CHECK (btrim(city) <> ''),
    postal_code varchar(20) NOT NULL CHECK (btrim(postal_code) <> ''),
    address_line varchar(500) NOT NULL CHECK (btrim(address_line) <> ''),
    is_default boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX user_addresses_owner_idx
    ON user_addresses (user_id, created_at DESC, id DESC);

CREATE UNIQUE INDEX user_addresses_one_default_idx
    ON user_addresses (user_id) WHERE is_default;

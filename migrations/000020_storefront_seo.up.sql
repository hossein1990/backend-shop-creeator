CREATE TABLE storefront_seo (
    id smallint PRIMARY KEY CHECK (id = 1),
    settings jsonb NOT NULL CHECK (jsonb_typeof(settings) = 'object')
);

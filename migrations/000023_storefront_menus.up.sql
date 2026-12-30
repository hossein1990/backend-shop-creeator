CREATE TABLE storefront_menus (
    placement text PRIMARY KEY CHECK (placement IN ('header', 'footer')),
    items jsonb NOT NULL CHECK (jsonb_typeof(items) = 'array')
);

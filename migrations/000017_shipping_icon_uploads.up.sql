ALTER TABLE shipping_methods DROP CONSTRAINT shipping_methods_icon_check;
ALTER TABLE shipping_methods ALTER COLUMN icon TYPE text;
ALTER TABLE shipping_methods ADD CONSTRAINT shipping_methods_icon_check CHECK (
    icon ~ '^[a-z][a-z0-9-]{0,79}$'
    OR starts_with(icon, 'data:image/png;base64,')
    OR starts_with(icon, 'data:image/jpeg;base64,')
);

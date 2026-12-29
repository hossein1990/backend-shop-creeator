ALTER TABLE shipping_methods DROP CONSTRAINT shipping_methods_icon_check;
ALTER TABLE shipping_methods ALTER COLUMN icon TYPE varchar(80);
ALTER TABLE shipping_methods ADD CONSTRAINT shipping_methods_icon_check CHECK (icon ~ '^[a-z][a-z0-9-]*$');

# Avin Style backend

Run the API from this directory with Go 1.22 or later. In PowerShell,
set the connection string for your local PostgreSQL instance:

```powershell
$env:DATABASE_URL = 'postgres://postgres:YOUR_PASSWORD@127.0.0.1:5432/shop_createro?sslmode=disable'
go run ./cmd/api
```

Replace the example credentials with your PostgreSQL credentials. URL-encode
reserved characters in the password. Use `sslmode=disable` only for local
development.

The default address is `http://127.0.0.1:8080`. Set `API_ADDR` to change it.
Startup verifies the database connection. `GET /healthz` checks the HTTP
process, and `GET /readyz` checks whether PostgreSQL is reachable.
Apply migrations separately.

## Database

The SQL migrations target PostgreSQL 13 or later. Apply the first migration
to a dedicated development database:

```sh
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000001_stores.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000002_users.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000003_users_account_fields.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000004_user_sessions.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000005_numeric_user_type.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000006_users_email.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000007_user_addresses.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000008_numeric_user_id.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000009_product_categories.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000010_categories_without_store.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000011_brands.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000012_product_attributes.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000013_products.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000014_product_codes_and_discounts.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000015_product_soft_delete.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000016_shipping_methods.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000017_shipping_icon_uploads.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000018_homepage.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000019_product_special_offer.up.sql
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 --single-transaction -f migrations/000020_storefront_seo.up.sql
```

## Homepage

| Method and path | Purpose |
|---|---|
| `GET /api/admin/homepage` | Read draft and published layouts. |
| `PUT /api/admin/homepage/draft` | Replace the draft with a body containing a `sections` array. |
| `POST /api/admin/homepage/publish` | Validate and publish the current draft. |
| `POST /api/admin/homepage/media` | Upload a PNG or JPEG data URL in the `image` property. |
| `GET /api/homepage` | Read the published sections and publication timestamp. |
| `GET /api/homepage/media/{id}` | Read an uploaded image for storefront display or preview. |

Sections use `id`, `type`, `version`, `enabled`, and `settings`. The
`hero_slider` version 1 takes a `settings.slides` array. Each slide uses
`id`, `enabled`, `desktop_image_id`, optional `mobile_image_id`, `alt`,
and an optional `link`. Links use `type` plus `target_id` for `product`
or `category`, or `url` for `url` links. Array order controls display order.
The public layout excludes disabled sections and slides. Uploaded media URLs
are public so the same image can render in the editor preview and storefront.

The `stores` table identifies each shop in the platform. Future shop-owned
tables will carry a `store_id`, and relationships between shop-owned rows
must preserve that store boundary. The first migration makes shop slugs
globally unique and stores new shops in draft status.

Membership, authentication, and authorization will be added before exposing
store management endpoints. Use the down migration only when dropping the
stores table and its data is intentional.

## Users

`internal/users` owns the platform-wide user record. It can create a user
and find one by mobile using a PostgreSQL-backed `*sql.DB`. Mobile numbers
must be supplied in international format, such as `+989121234567`.
The users migration can also be applied independently on an empty database.
Store membership will reference user IDs separately from account identity.
Migration 000008 replaces user UUIDs with numeric IDs and remaps existing
sessions and addresses. Apply it in one transaction. Restoring the original
UUID identifiers requires a database backup.
### Registration and login

Send `mobile`, `first_name`, `last_name`, and `password` as JSON to
`POST /api/auth/register`. Use an international mobile number and a
password of at least 8 characters and at most 72 bytes. The two names
are stored together in `full_name`. A successful request returns
`201 Created` with an active account.

After applying the sessions migration, send a JSON body to
`POST /api/auth/login` with `mobile` in international format and `password`.
The account must be active and have a bcrypt hash in `password_hash`.
Successful login returns a bearer token that expires after 24 hours.
Only the token digest is stored.

`PATCH /api/auth/profile` accepts a bearer token from the account owner.
Send `first_name` and `last_name` together to change the stored full name.
Send `email` to update it, or an empty string to remove it. The response
contains the updated `full_name`, `mobile`, and `email`.

`PATCH /api/account/addresses/{id}` edits an address owned by the active
bearer session. Send any of `recipient_name`, `recipient_mobile`,
`province`, `city`, `postal_code`, `address_line`, and `is_default`.
The recipient mobile uses the international format. Missing addresses
and addresses owned by another user both return HTTP 404.

`GET /api/admin/addresses` lists saved addresses with their account owner's
ID and name. Only an active administrator session can use this endpoint.
`PATCH /api/admin/addresses/{id}` lets administrators edit a saved address
using the same fields as the account address endpoint.

`GET /api/admin/categories?limit=50&offset=0` lists product categories.
Categories are global and their slugs are unique. The endpoint requires an
active administrator session.
`POST /api/admin/categories` creates a category. Send `name` and `slug`,
with optional `parent_id`, `description`, and `image_url`. Omit
`parent_id` or send null for a top-level category. A successful response
is HTTP 201. Duplicate slugs return 409 and a missing parent returns 404.
For local file selection, `image_url` also accepts a JPEG or PNG base64
data URL with up to 1 MiB decoded. The response exposes the saved image
via `/api/category-images/{id}`.
`PUT /api/admin/categories/{id}` updates category details using the same
fields. Send `parent_id: null` for a root category. Omit `image_url` to
keep the current image or send an empty string to remove it.
`DELETE /api/admin/categories/{id}` deletes a category and returns HTTP
204. A category with child categories returns HTTP 409.

`GET /api/admin/brands?limit=50&offset=0` lists brands. It requires an
active administrator session and returns `brands`, `limit`, `offset`
and `has_more`.
`POST /api/admin/brands` creates a brand for an active administrator. Send
`name_fa` and `slug`, with optional `name_en`, `logo_text`, `description`,
and `status` (defaults to `active`). Duplicate slugs return HTTP 409.
`PUT /api/admin/brands/{id}` edits a brand using the same fields and
returns the updated row. A missing brand returns HTTP 404.
`DELETE /api/admin/brands/{id}` deletes a brand and returns HTTP 204.
A missing brand returns HTTP 404 and a referenced brand returns HTTP 409.

`GET /api/admin/users?limit=25&offset=0` lists users, newest first. Send
`Authorization: Bearer <access_token>` from an active administrator account.
Missing or invalid sessions and non-admin accounts receive HTTP 403.
The response contains `users`, `limit`, `offset`, and `has_more`.

`PATCH /api/admin/users/{id}` uses the same administrator authorization.
Send any of `full_name`, `mobile`, `user_type` (0 or 1), and `active`
in a JSON object. The response is the updated user. A missing user
returns HTTP 404, and a duplicate mobile returns HTTP 409.

The database defaults to `user_type = 0` (regular user) and `active = false`.
Registration explicitly sets `active = true` and uses the default user type.
The value `1` identifies platform administrators, separate from future store roles.
Credentials and activation challenges are stored as hashes. An activation
hash and its expiration must be set or cleared together. Password hashes
can be null for accounts without password sign-in.

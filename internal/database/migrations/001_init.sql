CREATE TABLE users (
    id bigserial PRIMARY KEY,
    email text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE categories (
    id bigserial PRIMARY KEY,
    name text NOT NULL UNIQUE
);
INSERT INTO categories(name) VALUES ('Дом и интерьер'), ('Электроника'), ('Аксессуары'), ('Канцелярия');
CREATE TABLE products (
    id bigserial PRIMARY KEY,
    seller_id bigint NOT NULL REFERENCES users(id),
    category_id bigint NOT NULL REFERENCES categories(id),
    title text NOT NULL,
    description text NOT NULL,
    price bigint NOT NULL CHECK (price > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE TABLE images (
    id bigserial PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id),
    object_key text NOT NULL UNIQUE,
    content_type text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE purchases (
    id bigserial PRIMARY KEY,
    product_id bigint NOT NULL UNIQUE REFERENCES products(id),
    buyer_id bigint NOT NULL REFERENCES users(id),
    points integer NOT NULL CHECK (points IN (0, 1)),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX products_title_trgm ON products USING gin (title gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX products_category_price ON products(category_id, price) WHERE deleted_at IS NULL;
CREATE INDEX products_created ON products(created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX images_product ON images(product_id);
CREATE INDEX purchases_created ON purchases(created_at);
CREATE INDEX purchases_buyer ON purchases(buyer_id);

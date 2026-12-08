-- Sample "shop" database for the Restoric walkthrough.
-- Deterministic: running it twice produces identical data.
CREATE EXTENSION IF NOT EXISTS pgcrypto;

DO $$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'shop_owner') THEN
    CREATE ROLE shop_owner;
  END IF;
END $$;

CREATE TABLE customers (
  id         bigint PRIMARY KEY,
  email      text   NOT NULL UNIQUE,
  name       text   NOT NULL,
  created_at timestamptz NOT NULL
);

CREATE TABLE products (
  id          bigint  PRIMARY KEY,
  sku         text    NOT NULL UNIQUE,
  title       text    NOT NULL,
  price_cents integer NOT NULL CHECK (price_cents > 0)
);

CREATE TABLE orders (
  id          bigserial PRIMARY KEY,
  customer_id bigint NOT NULL REFERENCES customers(id),
  status      text   NOT NULL,
  ordered_at  timestamptz NOT NULL
);

CREATE TABLE order_items (
  order_id   bigint  NOT NULL REFERENCES orders(id),
  product_id bigint  NOT NULL REFERENCES products(id),
  quantity   integer NOT NULL CHECK (quantity > 0),
  PRIMARY KEY (order_id, product_id)
);

CREATE INDEX orders_customer_idx ON orders (customer_id);

INSERT INTO customers
SELECT i, 'customer' || i || '@example.com', 'Customer ' || i,
       timestamptz '2026-01-01' + i * interval '7 minutes'
FROM generate_series(1, 1000) i;

INSERT INTO products
SELECT i, 'SKU-' || lpad(i::text, 5, '0'), 'Product ' || i, 100 + (i * 37) % 9900
FROM generate_series(1, 200) i;

INSERT INTO orders (customer_id, status, ordered_at)
SELECT 1 + (i * 7919) % 1000,
       (ARRAY['paid', 'shipped', 'delivered'])[1 + i % 3],
       timestamptz '2026-02-01' + i * interval '3 minutes'
FROM generate_series(1, 20000) i;

-- Three distinct products per order.
INSERT INTO order_items
SELECT o.id, 1 + (o.id * k * 13) % 200, 1 + (o.id + k) % 4
FROM orders o CROSS JOIN generate_series(1, 3) k
ON CONFLICT DO NOTHING;

ALTER TABLE customers   OWNER TO shop_owner;
ALTER TABLE products    OWNER TO shop_owner;
ALTER TABLE orders      OWNER TO shop_owner;
ALTER TABLE order_items OWNER TO shop_owner;

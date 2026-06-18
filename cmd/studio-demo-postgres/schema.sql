-- schema.sql — the same small e-commerce schema as the MySQL demo, in Postgres
-- syntax, applied as a plain SQL migration. Idempotent: tables use IF NOT EXISTS;
-- seeds insert only when the table is empty and reference parents by natural key
-- (so no explicit ids and no sequence fix-ups).

CREATE TABLE IF NOT EXISTS categories (
  id   SERIAL PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  slug TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS customers (
  id         SERIAL PRIMARY KEY,
  name       TEXT NOT NULL,
  email      TEXT NOT NULL UNIQUE,
  country    CHAR(2) NOT NULL DEFAULT 'US',
  vip        BOOLEAN NOT NULL DEFAULT false,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS products (
  id          SERIAL PRIMARY KEY,
  category_id INT NOT NULL REFERENCES categories(id),
  name        TEXT NOT NULL,
  sku         TEXT NOT NULL UNIQUE,
  price       NUMERIC(10,2) NOT NULL,
  stock       INT NOT NULL DEFAULT 0,
  active      BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE IF NOT EXISTS orders (
  id          SERIAL PRIMARY KEY,
  customer_id INT NOT NULL REFERENCES customers(id),
  status      TEXT NOT NULL DEFAULT 'pending',
  total       NUMERIC(10,2) NOT NULL DEFAULT 0,
  placed_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS order_items (
  id         SERIAL PRIMARY KEY,
  order_id   INT NOT NULL REFERENCES orders(id),
  product_id INT NOT NULL REFERENCES products(id),
  quantity   INT NOT NULL DEFAULT 1,
  unit_price NUMERIC(10,2) NOT NULL
);

CREATE TABLE IF NOT EXISTS reviews (
  id          SERIAL PRIMARY KEY,
  product_id  INT NOT NULL REFERENCES products(id),
  customer_id INT NOT NULL REFERENCES customers(id),
  rating      SMALLINT NOT NULL,
  body        TEXT,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO categories (name, slug)
SELECT v.name, v.slug FROM (VALUES
  ('Electronics','electronics'), ('Books','books'), ('Home','home'), ('Toys','toys')
) AS v(name, slug)
WHERE NOT EXISTS (SELECT 1 FROM categories);

INSERT INTO customers (name, email, country, vip)
SELECT v.name, v.email, v.country, v.vip FROM (VALUES
  ('Ada Lovelace','ada@example.com','GB',true),
  ('Linus Torvalds','linus@example.com','FI',false),
  ('Grace Hopper','grace@example.com','US',true),
  ('Edsger Dijkstra','edsger@example.com','NL',false),
  ('Margaret Hamilton','margaret@example.com','US',false)
) AS v(name, email, country, vip)
WHERE NOT EXISTS (SELECT 1 FROM customers);

INSERT INTO products (category_id, name, sku, price, stock, active)
SELECT c.id, v.name, v.sku, v.price, v.stock, v.active FROM (VALUES
  ('electronics','Mechanical Keyboard','KB-001',89.00,120,true),
  ('electronics','USB-C Hub','HUB-002',39.50,0,true),
  ('books','The Go Programming Language','BK-003',34.99,50,true),
  ('home','Desk Lamp','LMP-004',24.00,35,true),
  ('toys','Building Blocks Set','TOY-005',19.99,200,false)
) AS v(catslug, name, sku, price, stock, active)
JOIN categories c ON c.slug = v.catslug
WHERE NOT EXISTS (SELECT 1 FROM products);

INSERT INTO orders (customer_id, status, total)
SELECT cu.id, v.status, v.total FROM (VALUES
  ('ada@example.com','paid',128.50),
  ('linus@example.com','pending',34.99),
  ('grace@example.com','shipped',89.00)
) AS v(email, status, total)
JOIN customers cu ON cu.email = v.email
WHERE NOT EXISTS (SELECT 1 FROM orders);

INSERT INTO reviews (product_id, customer_id, rating, body)
SELECT p.id, cu.id, v.rating, v.body FROM (VALUES
  ('KB-001','ada@example.com',5,'Crisp switches, great build quality.'),
  ('BK-003','linus@example.com',4,'A classic. Dense but worth it.'),
  ('KB-001','grace@example.com',5,'My daily driver now.')
) AS v(sku, email, rating, body)
JOIN products p ON p.sku = v.sku
JOIN customers cu ON cu.email = v.email
WHERE NOT EXISTS (SELECT 1 FROM reviews);

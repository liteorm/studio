-- schema.sql — the same small e-commerce schema as the other demos, in T-SQL,
-- applied as a plain SQL migration. Each statement is self-contained (no internal
-- `;`), so it batches without GO separators. Idempotent: `IF OBJECT_ID … CREATE`
-- for tables; seeds insert only when empty and reference parents by natural key
-- (so IDENTITY assigns ids — no SET IDENTITY_INSERT needed).

IF OBJECT_ID('categories', 'U') IS NULL CREATE TABLE categories (
  id   INT IDENTITY(1,1) PRIMARY KEY,
  name NVARCHAR(80) NOT NULL UNIQUE,
  slug NVARCHAR(80) NOT NULL UNIQUE
);

IF OBJECT_ID('customers', 'U') IS NULL CREATE TABLE customers (
  id         INT IDENTITY(1,1) PRIMARY KEY,
  name       NVARCHAR(120) NOT NULL,
  email      NVARCHAR(160) NOT NULL UNIQUE,
  country    CHAR(2) NOT NULL DEFAULT 'US',
  vip        BIT NOT NULL DEFAULT 0,
  created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
);

IF OBJECT_ID('products', 'U') IS NULL CREATE TABLE products (
  id          INT IDENTITY(1,1) PRIMARY KEY,
  category_id INT NOT NULL REFERENCES categories(id),
  name        NVARCHAR(160) NOT NULL,
  sku         NVARCHAR(40) NOT NULL UNIQUE,
  price       DECIMAL(10,2) NOT NULL,
  stock       INT NOT NULL DEFAULT 0,
  active      BIT NOT NULL DEFAULT 1
);

IF OBJECT_ID('orders', 'U') IS NULL CREATE TABLE orders (
  id          INT IDENTITY(1,1) PRIMARY KEY,
  customer_id INT NOT NULL REFERENCES customers(id),
  status      NVARCHAR(20) NOT NULL DEFAULT 'pending',
  total       DECIMAL(10,2) NOT NULL DEFAULT 0,
  placed_at   DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
);

IF OBJECT_ID('order_items', 'U') IS NULL CREATE TABLE order_items (
  id         INT IDENTITY(1,1) PRIMARY KEY,
  order_id   INT NOT NULL REFERENCES orders(id),
  product_id INT NOT NULL REFERENCES products(id),
  quantity   INT NOT NULL DEFAULT 1,
  unit_price DECIMAL(10,2) NOT NULL
);

IF OBJECT_ID('reviews', 'U') IS NULL CREATE TABLE reviews (
  id          INT IDENTITY(1,1) PRIMARY KEY,
  product_id  INT NOT NULL REFERENCES products(id),
  customer_id INT NOT NULL REFERENCES customers(id),
  rating      SMALLINT NOT NULL,
  body        NVARCHAR(MAX),
  created_at  DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
);

IF NOT EXISTS (SELECT 1 FROM categories) INSERT INTO categories (name, slug) VALUES
  ('Electronics','electronics'), ('Books','books'), ('Home','home'), ('Toys','toys');

IF NOT EXISTS (SELECT 1 FROM customers) INSERT INTO customers (name, email, country, vip) VALUES
  ('Ada Lovelace','ada@example.com','GB',1),
  ('Linus Torvalds','linus@example.com','FI',0),
  ('Grace Hopper','grace@example.com','US',1),
  ('Edsger Dijkstra','edsger@example.com','NL',0),
  ('Margaret Hamilton','margaret@example.com','US',0);

IF NOT EXISTS (SELECT 1 FROM products) INSERT INTO products (category_id, name, sku, price, stock, active)
  SELECT c.id, v.name, v.sku, v.price, v.stock, v.active FROM (VALUES
    ('electronics','Mechanical Keyboard','KB-001',89.00,120,1),
    ('electronics','USB-C Hub','HUB-002',39.50,0,1),
    ('books','The Go Programming Language','BK-003',34.99,50,1),
    ('home','Desk Lamp','LMP-004',24.00,35,1),
    ('toys','Building Blocks Set','TOY-005',19.99,200,0)
  ) AS v(catslug, name, sku, price, stock, active)
  JOIN categories c ON c.slug = v.catslug;

IF NOT EXISTS (SELECT 1 FROM orders) INSERT INTO orders (customer_id, status, total)
  SELECT cu.id, v.status, v.total FROM (VALUES
    ('ada@example.com','paid',128.50),
    ('linus@example.com','pending',34.99),
    ('grace@example.com','shipped',89.00)
  ) AS v(email, status, total)
  JOIN customers cu ON cu.email = v.email;

IF NOT EXISTS (SELECT 1 FROM reviews) INSERT INTO reviews (product_id, customer_id, rating, body)
  SELECT p.id, cu.id, v.rating, v.body FROM (VALUES
    ('KB-001','ada@example.com',5,'Crisp switches, great build quality.'),
    ('BK-003','linus@example.com',4,'A classic. Dense but worth it.'),
    ('KB-001','grace@example.com',5,'My daily driver now.')
  ) AS v(sku, email, rating, body)
  JOIN products p ON p.sku = v.sku
  JOIN customers cu ON cu.email = v.email;

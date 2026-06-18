-- schema.sql — a small e-commerce schema applied as a plain SQL migration.
-- It stands in for "a database your app already owns": the studio is then mounted
-- over it with NO Go models, so everything you see comes from live MySQL
-- introspection. Statements are idempotent (IF NOT EXISTS / INSERT IGNORE) so the
-- demo can be re-run safely.

CREATE TABLE IF NOT EXISTS categories (
  id   INT AUTO_INCREMENT PRIMARY KEY,
  name VARCHAR(80) NOT NULL UNIQUE,
  slug VARCHAR(80) NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS customers (
  id         INT AUTO_INCREMENT PRIMARY KEY,
  name       VARCHAR(120) NOT NULL,
  email      VARCHAR(160) NOT NULL UNIQUE,
  country    CHAR(2) NOT NULL DEFAULT 'US',
  vip        TINYINT(1) NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS products (
  id          INT AUTO_INCREMENT PRIMARY KEY,
  category_id INT NOT NULL,
  name        VARCHAR(160) NOT NULL,
  sku         VARCHAR(40) NOT NULL UNIQUE,
  price       DECIMAL(10,2) NOT NULL,
  stock       INT NOT NULL DEFAULT 0,
  active      TINYINT(1) NOT NULL DEFAULT 1,
  CONSTRAINT fk_products_category FOREIGN KEY (category_id) REFERENCES categories(id)
);

CREATE TABLE IF NOT EXISTS orders (
  id          INT AUTO_INCREMENT PRIMARY KEY,
  customer_id INT NOT NULL,
  status      VARCHAR(20) NOT NULL DEFAULT 'pending',
  total       DECIMAL(10,2) NOT NULL DEFAULT 0,
  placed_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT fk_orders_customer FOREIGN KEY (customer_id) REFERENCES customers(id)
);

CREATE TABLE IF NOT EXISTS order_items (
  id         INT AUTO_INCREMENT PRIMARY KEY,
  order_id   INT NOT NULL,
  product_id INT NOT NULL,
  quantity   INT NOT NULL DEFAULT 1,
  unit_price DECIMAL(10,2) NOT NULL,
  CONSTRAINT fk_items_order   FOREIGN KEY (order_id)   REFERENCES orders(id),
  CONSTRAINT fk_items_product FOREIGN KEY (product_id) REFERENCES products(id)
);

CREATE TABLE IF NOT EXISTS reviews (
  id          INT AUTO_INCREMENT PRIMARY KEY,
  product_id  INT NOT NULL,
  customer_id INT NOT NULL,
  rating      TINYINT NOT NULL,
  body        TEXT,
  created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT fk_reviews_product  FOREIGN KEY (product_id)  REFERENCES products(id),
  CONSTRAINT fk_reviews_customer FOREIGN KEY (customer_id) REFERENCES customers(id)
);

INSERT IGNORE INTO categories (id, name, slug) VALUES
  (1, 'Electronics', 'electronics'),
  (2, 'Books', 'books'),
  (3, 'Home', 'home'),
  (4, 'Toys', 'toys');

INSERT IGNORE INTO customers (id, name, email, country, vip) VALUES
  (1, 'Ada Lovelace', 'ada@example.com', 'GB', 1),
  (2, 'Linus Torvalds', 'linus@example.com', 'FI', 0),
  (3, 'Grace Hopper', 'grace@example.com', 'US', 1),
  (4, 'Edsger Dijkstra', 'edsger@example.com', 'NL', 0),
  (5, 'Margaret Hamilton', 'margaret@example.com', 'US', 0);

INSERT IGNORE INTO products (id, category_id, name, sku, price, stock, active) VALUES
  (1, 1, 'Mechanical Keyboard', 'KB-001', 89.00, 120, 1),
  (2, 1, 'USB-C Hub', 'HUB-002', 39.50, 0, 1),
  (3, 2, 'The Go Programming Language', 'BK-003', 34.99, 50, 1),
  (4, 3, 'Desk Lamp', 'LMP-004', 24.00, 35, 1),
  (5, 4, 'Building Blocks Set', 'TOY-005', 19.99, 200, 0);

INSERT IGNORE INTO orders (id, customer_id, status, total) VALUES
  (1, 1, 'paid', 128.50),
  (2, 2, 'pending', 34.99),
  (3, 3, 'shipped', 89.00),
  (4, 1, 'paid', 19.99);

INSERT IGNORE INTO order_items (id, order_id, product_id, quantity, unit_price) VALUES
  (1, 1, 1, 1, 89.00),
  (2, 1, 2, 1, 39.50),
  (3, 2, 3, 1, 34.99),
  (4, 3, 1, 1, 89.00),
  (5, 4, 5, 1, 19.99);

INSERT IGNORE INTO reviews (id, product_id, customer_id, rating, body) VALUES
  (1, 1, 1, 5, 'Crisp switches, great build quality.'),
  (2, 3, 2, 4, 'A classic. Dense but worth it.'),
  (3, 1, 3, 5, 'My daily driver now.'),
  (4, 4, 4, 3, 'Does the job, a bit dim.');

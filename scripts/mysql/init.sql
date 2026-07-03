CREATE DATABASE IF NOT EXISTS vblog_stage1_book_api
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_unicode_ci;

CREATE USER IF NOT EXISTS 'book_api'@'127.0.0.1' IDENTIFIED BY 'book_api_123456';
CREATE USER IF NOT EXISTS 'book_api'@'localhost' IDENTIFIED BY 'book_api_123456';

GRANT ALL PRIVILEGES ON vblog_stage1_book_api.* TO 'book_api'@'127.0.0.1';
GRANT ALL PRIVILEGES ON vblog_stage1_book_api.* TO 'book_api'@'localhost';

FLUSH PRIVILEGES;

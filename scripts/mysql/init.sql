CREATE DATABASE IF NOT EXISTS vblog_stage1_book_api
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_unicode_ci;

CREATE USER IF NOT EXISTS 'book_api'@'%' IDENTIFIED BY 'book_api_123456';
CREATE USER IF NOT EXISTS 'book_api'@'127.0.0.1' IDENTIFIED BY 'book_api_123456';
CREATE USER IF NOT EXISTS 'book_api'@'localhost' IDENTIFIED BY 'book_api_123456';

GRANT ALL PRIVILEGES ON vblog_stage1_book_api.* TO 'book_api'@'%';
GRANT ALL PRIVILEGES ON vblog_stage1_book_api.* TO 'book_api'@'127.0.0.1';
GRANT ALL PRIVILEGES ON vblog_stage1_book_api.* TO 'book_api'@'localhost';

FLUSH PRIVILEGES;

USE vblog_stage1_book_api;

CREATE TABLE IF NOT EXISTS users (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  username VARCHAR(64) NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  display_name VARCHAR(64) NOT NULL,
  email VARCHAR(128) NOT NULL DEFAULT '',
  phone VARCHAR(32) NOT NULL DEFAULT '',
  status VARCHAR(32) NOT NULL DEFAULT 'active',
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  deleted_at DATETIME(3) NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_users_username (username),
  KEY idx_users_status (status),
  KEY idx_users_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

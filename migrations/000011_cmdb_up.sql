CREATE TABLE cmdb_hosts (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  hostname VARCHAR(128) NOT NULL,
  ip VARCHAR(45) NOT NULL,
  os VARCHAR(64) NOT NULL DEFAULT '',
  cpu_cores INT NOT NULL DEFAULT 0,
  memory_mb BIGINT NOT NULL DEFAULT 0,
  disk_gb BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(32) NOT NULL DEFAULT 'online',
  environment VARCHAR(32) NOT NULL,
  owner_id BIGINT UNSIGNED NOT NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  deleted_at DATETIME(3) NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_cmdb_hosts_hostname (hostname),
  UNIQUE KEY uk_cmdb_hosts_ip (ip),
  KEY idx_cmdb_hosts_filter (environment, status, owner_id),
  KEY idx_cmdb_hosts_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE cmdb_tags (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name VARCHAR(64) NOT NULL,
  color VARCHAR(16) NOT NULL DEFAULT '',
  PRIMARY KEY (id),
  UNIQUE KEY uk_cmdb_tags_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE cmdb_host_tags (
  host_id BIGINT UNSIGNED NOT NULL,
  tag_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY (host_id, tag_id),
  KEY idx_cmdb_host_tags_tag_id (tag_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE cmdb_asset_changes (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  asset_type VARCHAR(32) NOT NULL,
  asset_id BIGINT UNSIGNED NOT NULL,
  field VARCHAR(64) NOT NULL,
  old_value TEXT NOT NULL,
  new_value TEXT NOT NULL,
  operator_id BIGINT UNSIGNED NOT NULL,
  request_id VARCHAR(64) NOT NULL DEFAULT '',
  changed_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_cmdb_changes_asset (asset_type, asset_id, changed_at),
  KEY idx_cmdb_changes_operator (operator_id, changed_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

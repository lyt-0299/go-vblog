CREATE TABLE cmdb_hosts (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  provider VARCHAR(32) NOT NULL DEFAULT 'manual',
  account VARCHAR(64) NOT NULL DEFAULT '',
  region VARCHAR(64) NOT NULL DEFAULT '',
  external_id VARCHAR(128) NOT NULL DEFAULT '',
  hostname VARCHAR(128) NOT NULL,
  private_ip VARCHAR(64) NOT NULL DEFAULT '',
  public_ip VARCHAR(64) NOT NULL DEFAULT '',
  os VARCHAR(128) NOT NULL DEFAULT '',
  environment VARCHAR(32) NOT NULL DEFAULT 'unassigned',
  owner_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  status VARCHAR(32) NOT NULL DEFAULT 'active',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  last_seen_at DATETIME(3) NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_cmdb_hosts_external (provider, account, region, external_id),
  KEY idx_cmdb_hosts_hostname (hostname),
  KEY idx_cmdb_hosts_private_ip (private_ip),
  KEY idx_cmdb_hosts_filter (environment, status, owner_id),
  KEY idx_cmdb_hosts_last_seen_at (last_seen_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE cmdb_asset_changes (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  asset_type VARCHAR(32) NOT NULL,
  asset_id BIGINT UNSIGNED NOT NULL,
  field VARCHAR(64) NOT NULL,
  old_value TEXT NOT NULL,
  new_value TEXT NOT NULL,
  operator_id BIGINT UNSIGNED NOT NULL,
  request_id VARCHAR(64) NOT NULL,
  changed_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_cmdb_asset_changes_asset (asset_type, asset_id, changed_at),
  KEY idx_cmdb_asset_changes_operator (operator_id, changed_at),
  KEY idx_cmdb_asset_changes_request_id (request_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE cmdb_sync_runs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  provider VARCHAR(32) NOT NULL,
  account VARCHAR(64) NOT NULL,
  region VARCHAR(64) NOT NULL,
  status VARCHAR(32) NOT NULL,
  pages BIGINT NOT NULL DEFAULT 0,
  discovered BIGINT NOT NULL DEFAULT 0,
  created BIGINT NOT NULL DEFAULT 0,
  updated BIGINT NOT NULL DEFAULT 0,
  failed BIGINT NOT NULL DEFAULT 0,
  error VARCHAR(512) NOT NULL DEFAULT '',
  started_at DATETIME(3) NOT NULL,
  finished_at DATETIME(3) NULL,
  PRIMARY KEY (id),
  KEY idx_cmdb_sync_runs_source (provider, account, region),
  KEY idx_cmdb_sync_runs_status (status),
  KEY idx_cmdb_sync_runs_started_at (started_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE cmdb_credentials (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name VARCHAR(64) NOT NULL,
  provider VARCHAR(32) NOT NULL,
  ciphertext BLOB NOT NULL,
  nonce VARBINARY(32) NOT NULL,
  key_version VARCHAR(32) NOT NULL,
  fingerprint VARCHAR(64) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_cmdb_credentials_name (name),
  KEY idx_cmdb_credentials_provider (provider),
  KEY idx_cmdb_credentials_fingerprint (fingerprint)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

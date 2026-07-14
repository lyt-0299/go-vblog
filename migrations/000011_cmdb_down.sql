-- 仅供尚未写入业务数据的开发环境回退。
-- 生产库执行前必须先备份 CMDB 资产、同步记录和凭据密文。
DROP TABLE IF EXISTS cmdb_credentials;
DROP TABLE IF EXISTS cmdb_sync_runs;
DROP TABLE IF EXISTS cmdb_asset_changes;
DROP TABLE IF EXISTS cmdb_hosts;

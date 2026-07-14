-- 仅供尚未写入业务数据的开发环境回退。
-- 生产库执行前必须先确认角色、绑定和范围数据已经备份并且旧版本不再依赖这些表。
DROP TABLE IF EXISTS role_scopes;
DROP TABLE IF EXISTS role_permissions;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS permissions;
DROP TABLE IF EXISTS roles;

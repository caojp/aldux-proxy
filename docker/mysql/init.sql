-- 创建数据库
CREATE DATABASE IF NOT EXISTS aldux_proxy CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- 授权
GRANT ALL PRIVILEGES ON aldux_proxy.* TO 'aldux'@'%';
FLUSH PRIVILEGES;

-- Initialize database
CREATE DATABASE IF NOT EXISTS my_project CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

USE my_project;

-- Grant privileges to app user
GRANT ALL PRIVILEGES ON my_project.* TO 'app'@'%';
FLUSH PRIVILEGES;

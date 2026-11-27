CREATE TABLE IF NOT EXISTS bike (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(120) NOT NULL,
    series VARCHAR(80) NOT NULL,
    price BIGINT UNSIGNED NOT NULL,
    params JSON NOT NULL,
    cover VARCHAR(500) NOT NULL,
    status ENUM('draft', 'published', 'offline') NOT NULL DEFAULT 'draft',
    sort INT UNSIGNED NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    deleted_at DATETIME(3) NULL,
    INDEX bike_public_order (status, deleted_at, sort, id),
    INDEX bike_price (status, deleted_at, price),
    INDEX bike_series (series, status, deleted_at, price)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS bike_image (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    bike_id BIGINT UNSIGNED NOT NULL,
    url VARCHAR(500) NOT NULL,
    type ENUM('cover', 'detail') NOT NULL,
    sort INT UNSIGNED NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX bike_image_order (bike_id, sort, id),
    CONSTRAINT bike_image_bike_fk FOREIGN KEY (bike_id) REFERENCES bike (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS banner (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title VARCHAR(120) NOT NULL,
    image VARCHAR(500) NOT NULL,
    bike_id BIGINT UNSIGNED NULL,
    status ENUM('draft', 'published', 'offline') NOT NULL DEFAULT 'draft',
    sort INT UNSIGNED NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX banner_public_order (status, sort, id),
    CONSTRAINT banner_bike_fk FOREIGN KEY (bike_id) REFERENCES bike (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS news (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title VARCHAR(120) NOT NULL,
    image VARCHAR(500) NOT NULL,
    summary VARCHAR(500) NOT NULL,
    bike_id BIGINT UNSIGNED NULL,
    status ENUM('draft', 'published', 'offline') NOT NULL DEFAULT 'draft',
    sort INT UNSIGNED NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX news_public_order (status, sort, id),
    CONSTRAINT news_bike_fk FOREIGN KEY (bike_id) REFERENCES bike (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS admin_user (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(80) NOT NULL UNIQUE,
    password_hash VARCHAR(100) NOT NULL,
    role ENUM('admin', 'operator') NOT NULL,
    status ENUM('active', 'disabled') NOT NULL DEFAULT 'active',
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS admin_session (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    admin_id BIGINT UNSIGNED NOT NULL,
    token_digest CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL UNIQUE,
    expires_at DATETIME(3) NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    INDEX admin_session_expiry (expires_at),
    CONSTRAINT admin_session_user_fk FOREIGN KEY (admin_id) REFERENCES admin_user (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

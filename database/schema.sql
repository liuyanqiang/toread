-- MySQL 8.0.16+. Select an empty database before applying this schema.

CREATE TABLE admin_user (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    username VARCHAR(64) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL,
    display_name VARCHAR(100) NOT NULL,
    email VARCHAR(254) DEFAULT NULL,
    password_hash VARCHAR(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    status ENUM('enabled', 'disabled') NOT NULL DEFAULT 'enabled',
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    last_login_at DATETIME(3) DEFAULT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_admin_user_username (username),
    UNIQUE KEY uq_admin_user_email (email),
    KEY ix_admin_user_status (status, id),
    CONSTRAINT ck_admin_user_system CHECK (is_system IN (FALSE, TRUE))
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE admin_role (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    code VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    name VARCHAR(100) NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    status ENUM('enabled', 'disabled') NOT NULL DEFAULT 'enabled',
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    is_super_admin BOOLEAN NOT NULL DEFAULT FALSE,
    super_admin_key TINYINT GENERATED ALWAYS AS (CASE WHEN is_super_admin = TRUE THEN 1 END) STORED,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_admin_role_code (code),
    UNIQUE KEY uq_admin_role_super_admin (super_admin_key),
    CONSTRAINT ck_admin_role_system CHECK (is_system IN (FALSE, TRUE)),
    CONSTRAINT ck_admin_role_super_admin CHECK (
        is_super_admin = FALSE OR (is_super_admin = TRUE AND is_system = TRUE AND status = 'enabled')
    )
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE admin_module (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    code VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    name VARCHAR(100) NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    icon VARCHAR(64) NOT NULL DEFAULT '',
    sort_order INT UNSIGNED NOT NULL DEFAULT 0,
    status ENUM('enabled', 'disabled') NOT NULL DEFAULT 'enabled',
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_admin_module_code (code),
    KEY ix_admin_module_sort (status, sort_order, id),
    CONSTRAINT ck_admin_module_system CHECK (is_system IN (FALSE, TRUE))
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE admin_menu (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    module_id BIGINT UNSIGNED NOT NULL,
    parent_id BIGINT UNSIGNED DEFAULT NULL,
    code VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    name VARCHAR(100) NOT NULL,
    route_path VARCHAR(255) CHARACTER SET ascii COLLATE ascii_general_ci DEFAULT NULL,
    icon VARCHAR(64) NOT NULL DEFAULT '',
    sort_order INT UNSIGNED NOT NULL DEFAULT 0,
    status ENUM('enabled', 'disabled') NOT NULL DEFAULT 'enabled',
    is_system BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_admin_menu_code (code),
    UNIQUE KEY uq_admin_menu_route (route_path),
    UNIQUE KEY uq_admin_menu_module_id (module_id, id),
    KEY ix_admin_menu_siblings (module_id, parent_id, sort_order, id),
    CONSTRAINT ck_admin_menu_system CHECK (is_system IN (FALSE, TRUE)),
    CONSTRAINT fk_admin_menu_module FOREIGN KEY (module_id) REFERENCES admin_module (id),
    CONSTRAINT fk_admin_menu_parent FOREIGN KEY (module_id, parent_id) REFERENCES admin_menu (module_id, id)
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE admin_permission (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    module_id BIGINT UNSIGNED NOT NULL,
    menu_id BIGINT UNSIGNED DEFAULT NULL,
    kind ENUM('module', 'menu', 'action') NOT NULL,
    code VARCHAR(160) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    name VARCHAR(100) NOT NULL,
    action_key VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
    status ENUM('enabled', 'disabled') NOT NULL DEFAULT 'enabled',
    module_read_id BIGINT UNSIGNED GENERATED ALWAYS AS (CASE WHEN kind = 'module' THEN module_id END) STORED,
    menu_read_id BIGINT UNSIGNED GENERATED ALWAYS AS (CASE WHEN kind = 'menu' THEN menu_id END) STORED,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_admin_permission_code (code),
    UNIQUE KEY uq_admin_permission_module_read (module_read_id),
    UNIQUE KEY uq_admin_permission_menu_read (menu_read_id),
    UNIQUE KEY uq_admin_permission_menu_action (menu_id, action_key),
    KEY ix_admin_permission_module_menu (module_id, menu_id),
    CONSTRAINT ck_admin_permission_scope CHECK (
        (kind = 'module' AND menu_id IS NULL AND action_key IS NULL)
        OR (kind = 'menu' AND menu_id IS NOT NULL AND action_key IS NULL)
        OR (kind = 'action' AND menu_id IS NOT NULL AND action_key IS NOT NULL AND CHAR_LENGTH(action_key) > 0)
    ),
    CONSTRAINT fk_admin_permission_module FOREIGN KEY (module_id) REFERENCES admin_module (id),
    CONSTRAINT fk_admin_permission_menu FOREIGN KEY (module_id, menu_id) REFERENCES admin_menu (module_id, id)
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE admin_user_role (
    user_id BIGINT UNSIGNED NOT NULL,
    role_id BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (user_id, role_id),
    KEY ix_admin_user_role_role (role_id, user_id),
    CONSTRAINT fk_admin_user_role_user FOREIGN KEY (user_id) REFERENCES admin_user (id) ON DELETE CASCADE,
    CONSTRAINT fk_admin_user_role_role FOREIGN KEY (role_id) REFERENCES admin_role (id)
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE admin_role_permission (
    role_id BIGINT UNSIGNED NOT NULL,
    permission_id BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (role_id, permission_id),
    KEY ix_admin_role_permission_permission (permission_id, role_id),
    CONSTRAINT fk_admin_role_permission_role FOREIGN KEY (role_id) REFERENCES admin_role (id) ON DELETE CASCADE,
    CONSTRAINT fk_admin_role_permission_permission FOREIGN KEY (permission_id) REFERENCES admin_permission (id)
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE admin_audit_log (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    actor_id BIGINT UNSIGNED DEFAULT NULL,
    actor_username VARCHAR(64) CHARACTER SET ascii COLLATE ascii_general_ci DEFAULT NULL,
    action VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    target_type VARCHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    target_id BIGINT UNSIGNED DEFAULT NULL,
    target_label VARCHAR(255) DEFAULT NULL,
    detail JSON DEFAULT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY ix_admin_audit_created (created_at, id),
    KEY ix_admin_audit_actor (actor_id, created_at, id),
    KEY ix_admin_audit_target (target_type, target_id, created_at, id),
    CONSTRAINT fk_admin_audit_actor FOREIGN KEY (actor_id) REFERENCES admin_user (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

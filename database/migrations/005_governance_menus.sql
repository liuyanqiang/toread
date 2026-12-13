-- Add read-only placeholders to the built-in governance module. Keep role grants unchanged.
SET NAMES utf8mb4;
START TRANSACTION;
SET @previous_revision = NULL;
SELECT revision INTO @previous_revision FROM admin_store WHERE id = 1 FOR UPDATE;

-- Skip conflicts individually. Never reuse a custom menu or an existing permission code.
INSERT INTO admin_menu (id, module_id, code, name, route_path, icon, sort_order, status, is_system)
SELECT CONCAT('menu-', a.code), g.id, a.code, a.name, a.route_path, a.icon, a.sort_order, 'enabled', TRUE
FROM admin_module g
CROSS JOIN (
    SELECT 'login_logs' AS code, '登录日志' AS name, '/login-logs' AS route_path, 'login' AS icon, 20 AS sort_order
    UNION ALL SELECT 'online_sessions', '在线会话', '/online-sessions', 'sessions', 30
    UNION ALL SELECT 'permission_audit', '权限审计', '/permission-audit', 'permissions', 40
    UNION ALL SELECT 'sensitive_actions', '敏感操作', '/sensitive-actions', 'key', 50
    UNION ALL SELECT 'security_policy', '安全策略', '/security-policy', 'setting', 60
) a
LEFT JOIN admin_menu m ON m.id = CONCAT('menu-', a.code) OR m.code = a.code
    OR m.route_path = a.route_path OR (m.module_id = g.id AND m.parent_id IS NULL AND m.name = a.name)
LEFT JOIN admin_permission p ON p.code = CONCAT(a.code, '.read')
WHERE g.id = 'module-governance' AND g.code = 'governance' AND g.is_system = TRUE
  AND @previous_revision IS NOT NULL AND m.id IS NULL AND p.id IS NULL;
SET @added_menus = ROW_COUNT();

-- Also repair a missing read permission on a matching system menu without changing its status.
INSERT INTO admin_permission (module_id, menu_id, kind, code, name, status)
SELECT m.module_id, m.id, 'menu', CONCAT(m.code, '.read'), m.name, m.status
FROM admin_menu m
JOIN admin_module g ON g.id = m.module_id
LEFT JOIN admin_permission p ON p.code = CONCAT(m.code, '.read') OR (p.menu_id = m.id AND p.kind = 'menu')
WHERE g.id = 'module-governance' AND g.code = 'governance' AND g.is_system = TRUE
  AND @previous_revision IS NOT NULL
  AND m.is_system = TRUE AND m.parent_id IS NULL AND m.id = CONCAT('menu-', m.code)
  AND m.code IN ('login_logs', 'online_sessions', 'permission_audit', 'sensitive_actions', 'security_policy')
  AND m.route_path = CONCAT('/', REPLACE(m.code, '_', '-')) AND p.id IS NULL;
SET @added_permissions = ROW_COUNT();

UPDATE admin_store SET revision = revision + 1
WHERE id = 1 AND (@added_menus > 0 OR @added_permissions > 0);
COMMIT;

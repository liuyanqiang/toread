-- Retire only untouched, unused placeholders introduced by 005.
-- Reapplying 005 restores the default menus and their unassigned read permissions.
SET NAMES utf8mb4;
START TRANSACTION;
SET @previous_revision = NULL;
SELECT revision INTO @previous_revision FROM admin_store WHERE id = 1 FOR UPDATE;

-- Capture the same set for both deletes.
SELECT JSON_ARRAYAGG(m.id) INTO @retired_menus
FROM admin_menu m
JOIN admin_module g ON g.id = m.module_id
JOIN (
    SELECT 'online_sessions' AS code, '在线会话' AS name, 'sessions' AS icon, 30 AS sort_order
    UNION ALL SELECT 'permission_audit', '权限审计', 'permissions', 40
    UNION ALL SELECT 'sensitive_actions', '敏感操作', 'key', 50
    UNION ALL SELECT 'security_policy', '安全策略', 'setting', 60
) d ON m.code = d.code AND m.id = CONCAT('menu-', d.code)
JOIN admin_permission p ON p.menu_id = m.id AND p.kind = 'menu'
WHERE @previous_revision IS NOT NULL
  AND g.id = 'module-governance' AND g.is_system = TRUE AND g.code = 'governance'
  AND m.is_system = TRUE AND m.parent_id IS NULL AND m.status = 'enabled'
  AND m.name = d.name AND m.icon = d.icon AND m.sort_order = d.sort_order
  AND m.route_path = CONCAT('/', REPLACE(m.code, '_', '-'))
  AND p.code = CONCAT(m.code, '.read') AND p.status = 'enabled' AND p.name = m.name
  AND NOT EXISTS (SELECT 1 FROM admin_menu WHERE parent_id = m.id)
  AND NOT EXISTS (SELECT 1 FROM admin_permission WHERE menu_id = m.id AND id <> p.id)
  AND NOT EXISTS (SELECT 1 FROM admin_role_permission WHERE permission_id = p.id);

DELETE FROM admin_permission WHERE kind = 'menu' AND JSON_CONTAINS(@retired_menus, JSON_QUOTE(menu_id));
DELETE FROM admin_menu WHERE JSON_CONTAINS(@retired_menus, JSON_QUOTE(id));
UPDATE admin_store SET revision = revision + 1 WHERE id = 1 AND @retired_menus IS NOT NULL;
COMMIT;

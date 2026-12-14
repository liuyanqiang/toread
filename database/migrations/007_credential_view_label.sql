-- Only rename the existing built-in action. Role grants and stored secrets are unchanged.
SET NAMES utf8mb4;
START TRANSACTION;
SET @previous_revision = NULL;
SELECT revision INTO @previous_revision FROM admin_store WHERE id = 1 FOR UPDATE;

UPDATE admin_permission p
JOIN admin_menu m ON m.id = p.menu_id AND m.module_id = p.module_id
SET p.name = '查看资源凭据（管理员和超管）'
WHERE @previous_revision IS NOT NULL
  AND m.id = 'menu-entries' AND m.code = 'entries' AND m.is_system = TRUE
  AND m.module_id IN ('module-projects', 'module-workspace')
  AND p.kind = 'action' AND p.code = 'entries.credential_view'
  AND p.action_key = 'credential_view' AND p.name = '查看资源凭据（仅超管）';
SET @updated_labels = ROW_COUNT();
UPDATE admin_store SET revision = revision + 1 WHERE id = 1 AND @updated_labels > 0;
COMMIT;

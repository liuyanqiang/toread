-- Run against the application database after 001, before starting the new API.
SET NAMES utf8mb4;
SET @entry_upgrade = IF(
    EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = DATABASE()
          AND table_name = 'admin_project_entry'
          AND column_name = 'credential_ciphertext'
    ),
    'SELECT 1',
    'ALTER TABLE admin_project_entry ADD COLUMN credential_ciphertext VARCHAR(4096) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '''' AFTER credential_ref'
);
PREPARE add_entry_credentials FROM @entry_upgrade;
EXECUTE add_entry_credentials;
DEALLOCATE PREPARE add_entry_credentials;

-- Only the built-in project resources menu may receive these actions.
-- Keep existing role grants unchanged, including on subsequent runs.
START TRANSACTION;
SELECT revision INTO @previous_revision FROM admin_store WHERE id = 1 FOR UPDATE;

INSERT INTO admin_permission (module_id, menu_id, kind, code, action_key, name, status, sort_order)
SELECT m.module_id, m.id, 'action', CONCAT('entries.', a.action_key), a.action_key, a.name, m.status, a.sort_order
FROM admin_menu m
JOIN admin_module g ON g.id = m.module_id
CROSS JOIN (
    SELECT 'credential_view' AS action_key, '查看资源凭据（仅超管）' AS name, 4 AS sort_order
    UNION ALL
    SELECT 'credential_edit', '管理资源凭据（仅超管）', 5
) a
LEFT JOIN admin_permission p ON p.menu_id = m.id AND p.action_key = a.action_key
WHERE g.id = 'module-projects' AND g.code = 'projects' AND g.is_system = TRUE
  AND m.id = 'menu-entries' AND m.code = 'entries' AND m.is_system = TRUE
  AND p.id IS NULL;

SET @added_actions = ROW_COUNT();
UPDATE admin_store SET revision = revision + 1 WHERE id = 1 AND @added_actions > 0;
COMMIT;

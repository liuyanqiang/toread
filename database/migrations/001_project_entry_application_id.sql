-- Select the existing application database before running this upgrade.
-- The service reads application_id at startup, so upgrade before deploying it.
SET @entry_upgrade = IF(
    EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = DATABASE()
          AND table_name = 'admin_project_entry'
          AND column_name = 'application_id'
    ),
    'SELECT 1',
    'ALTER TABLE admin_project_entry ADD COLUMN application_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '''' AFTER url'
);
PREPARE add_entry_application_id FROM @entry_upgrade;
EXECUTE add_entry_application_id;
DEALLOCATE PREPARE add_entry_application_id;

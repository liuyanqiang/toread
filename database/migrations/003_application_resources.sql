-- Apply after 001 and 002. Only add missing fields, leaving existing rows and dictionaries intact.
SELECT CONCAT_WS(', ',
    IF(COUNT(CASE WHEN column_name = 'model_names' THEN 1 END) = 0,
       'ADD COLUMN model_names VARCHAR(2048) NOT NULL DEFAULT '''' AFTER application_id', NULL),
    IF(COUNT(CASE WHEN column_name = 'connection_command' THEN 1 END) = 0,
       'ADD COLUMN connection_command TEXT NULL AFTER connection_method', NULL)
) INTO @entry_columns
FROM information_schema.columns
WHERE table_schema = DATABASE() AND table_name = 'admin_project_entry';

SET @entry_upgrade = IF(@entry_columns = '', 'SELECT 1', CONCAT('ALTER TABLE admin_project_entry ', @entry_columns));
PREPARE add_entry_fields FROM @entry_upgrade;
EXECUTE add_entry_fields;
DEALLOCATE PREPARE add_entry_fields;

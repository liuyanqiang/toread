-- Apply after 003. Keep custom options and any environment still in use.
SET NAMES utf8mb4;
START TRANSACTION;
SELECT revision INTO @previous_revision FROM admin_store WHERE id = 1 FOR UPDATE;

INSERT INTO admin_dictionary_item (id, dictionary_id, name, item_value, description, sort_order, status)
SELECT CONCAT('dict-', a.code, '-', a.item_value), d.id, a.name, a.item_value, '', a.sort_order, 'enabled'
FROM admin_dictionary d
JOIN (
    SELECT 'resource_type' AS code, 'platform' AS item_value, '平台入口' AS name, 70 AS sort_order
    UNION ALL SELECT 'resource_type', 'log', '日志', 80
    UNION ALL SELECT 'resource_type', 'k8s', 'K8s 应用', 90
    UNION ALL SELECT 'resource_type', 'ai_application', 'AI 应用', 100
    UNION ALL SELECT 'resource_type', 'security_audit', '安全审核', 110
    UNION ALL SELECT 'database_engine', 'starrocks', 'StarRocks', 50
    UNION ALL SELECT 'database_engine', 'oceanbase', 'OceanBase', 60
    UNION ALL SELECT 'database_engine', 'elasticsearch', 'Elasticsearch', 70
    UNION ALL SELECT 'database_engine', 'milvus', 'Milvus', 80
    UNION ALL SELECT 'database_engine', 'clickhouse', 'ClickHouse', 90
) a ON d.code = a.code AND d.id = CONCAT('dict-', a.code)
LEFT JOIN admin_dictionary_item i ON i.dictionary_id = d.id AND (i.item_value = a.item_value OR i.name = a.name)
WHERE i.id IS NULL;
SET @added_options = ROW_COUNT();

DELETE i FROM admin_dictionary_item i
JOIN admin_dictionary d ON d.id = i.dictionary_id AND d.code = 'environment'
LEFT JOIN admin_project_entry e ON e.environment_id = i.id
WHERE d.id = 'dict-environment' AND e.id IS NULL AND i.description = '' AND i.status = 'enabled'
  AND ((i.id = 'dict-environment-dev' AND i.item_value = 'dev' AND i.name = '开发' AND i.sort_order = 20)
    OR (i.id = 'dict-environment-staging' AND i.item_value = 'staging' AND i.name = '预发布' AND i.sort_order = 40));
SET @removed_options = ROW_COUNT();
UPDATE admin_store SET revision = revision + 1
WHERE id = 1 AND (@added_options > 0 OR @removed_options > 0);
COMMIT;

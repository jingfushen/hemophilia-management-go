-- =============================================================================
-- 血友病管理系统 - 数据库性能优化
-- 针对内网穿透场景的索引优化
-- =============================================================================

-- 1. patients 表索引优化
-- ========================================

-- 主键索引（已存在）
-- ALTER TABLE patients ADD PRIMARY KEY (id);

-- 手机号索引（常用于登录和查询）
ALTER TABLE patients ADD INDEX idx_phone (phone);

-- 姓名索引（常用于搜索）
ALTER TABLE patients ADD INDEX idx_name (name);

-- 患者类型索引（常用于统计）
ALTER TABLE patients ADD INDEX idx_hemophilia_type (hemophilia_type);

-- 复合索引：姓名 + 手机号（优化搜索性能）
ALTER TABLE patients ADD INDEX idx_name_phone (name, phone);

-- 基线活性索引（常用于筛选低活性患者）
ALTER TABLE patients ADD INDEX idx_baseline_activity (baseline_activity);

-- 注册日期索引（常用于时间范围查询）
ALTER TABLE patients ADD INDEX idx_registration_date (registration_date);

-- 2. injection_records 表索引优化
-- ========================================

-- 外键索引（患者ID，常用于关联查询）
ALTER TABLE injection_records ADD INDEX idx_patient_id (patient_id);

-- 注射时间索引（常用于时间范围查询和排序）
ALTER TABLE injection_records ADD INDEX idx_injection_time (injection_time);

-- 因子类型索引（常用于统计）
ALTER TABLE injection_records ADD INDEX idx_factor_type (factor_type);

-- 复合索引：患者ID + 注射时间（优化患者记录查询）
ALTER TABLE injection_records ADD INDEX idx_patient_injection (patient_id, injection_time);

-- 复合索引：注射时间 + 因子类型（优化统计查询）
ALTER TABLE injection_records ADD INDEX idx_time_factor (injection_time, factor_type);

-- 3. patient_messages 表索引优化
-- ========================================

-- 患者ID索引（常用于关联查询）
ALTER TABLE patient_messages ADD INDEX idx_pm_patient_id (patient_id);

-- 状态索引（常用于筛选）
ALTER TABLE patient_messages ADD INDEX idx_pm_status (status);

-- 创建时间索引（常用于时间范围查询）
ALTER TABLE patient_messages ADD INDEX idx_pm_created_at (created_at);

-- 复合索引：患者ID + 创建时间（优化患者留言列表查询）
ALTER TABLE patient_messages ADD INDEX idx_pm_patient_created (patient_id, created_at);

-- DICOM批次ID索引（常用于影像关联）
ALTER TABLE patient_messages ADD INDEX idx_pm_dicom_batch (dicom_batch_id);

-- 4. doctor_replies 表索引优化
-- ========================================

-- 留言ID索引（常用于关联查询）
ALTER TABLE doctor_replies ADD INDEX idx_dr_message_id (message_id);

-- 医生ID索引（常用于统计）
ALTER TABLE doctor_replies ADD INDEX idx_dr_doctor_id (doctor_id);

-- 创建时间索引
ALTER TABLE doctor_replies ADD INDEX idx_dr_created_at (created_at);

-- 复合索引：留言ID + 创建时间（优化留言回复查询）
ALTER TABLE doctor_replies ADD INDEX idx_dr_message_created (message_id, created_at);

-- 5. doctors 表索引优化
-- ========================================

-- 手机号索引（常用于登录）
ALTER TABLE doctors ADD INDEX idx_doctor_phone (phone);

-- 状态索引（常用于筛选在职医生）
ALTER TABLE doctors ADD INDEX idx_doctor_status (status);

-- 医院索引（常用于按医院查询）
ALTER TABLE doctors ADD INDEX idx_doctor_hospital (hospital);

-- 6. patient_dicom_images 表索引优化
-- ========================================

-- 患者ID索引
ALTER TABLE patient_dicom_images ADD INDEX idx_dicom_patient_id (patient_id);

-- 批次ID索引（常用于批量查询）
ALTER TABLE patient_dicom_images ADD INDEX idx_dicom_batch_id (upload_batch_id);

-- 状态索引（常用于筛选有效影像）
ALTER TABLE patient_dicom_images ADD INDEX idx_dicom_status (status);

-- 创建时间索引
ALTER TABLE patient_dicom_images ADD INDEX idx_dicom_created_at (created_at);

-- 复合索引：患者ID + 批次ID + 状态（优化DICOM查询）
ALTER TABLE patient_dicom_images ADD INDEX idx_dicom_patient_batch_status (patient_id, upload_batch_id, status);

-- 7. 查询缓存表（新增，用于存储复杂查询结果）
-- ========================================
CREATE TABLE IF NOT EXISTS query_cache (
    cache_key VARCHAR(255) PRIMARY KEY,
    cache_data LONGTEXT NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMP NOT NULL,
    INDEX idx_expires (expires_at)
) ENGINE=MEMORY DEFAULT CHARSET=utf8mb4;

-- 8. API请求日志表（用于性能监控）
-- ========================================
CREATE TABLE IF NOT EXISTS api_request_logs (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    api_endpoint VARCHAR(255) NOT NULL,
    method VARCHAR(10) NOT NULL,
    response_time_ms DECIMAL(10,2) NOT NULL,
    status_code INT NOT NULL,
    ip_address VARCHAR(45),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_endpoint (api_endpoint),
    INDEX idx_created_at (created_at),
    INDEX idx_response_time (response_time_ms)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 9. 慢查询日志表
-- ========================================
CREATE TABLE IF NOT EXISTS slow_query_logs (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    query_text TEXT NOT NULL,
    execution_time_ms DECIMAL(10,2) NOT NULL,
    query_params TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_execution_time (execution_time_ms),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- =============================================================================
-- 优化后的查询示例
-- =============================================================================

-- 示例1：优化患者列表查询（带分页）
-- 优化前：SELECT * FROM patients ORDER BY id DESC LIMIT 20 OFFSET 0;
-- 优化后：
EXPLAIN SELECT 
    id, phone, name, gender, age, hemophilia_type, 
    province, city, baseline_activity, registration_date 
FROM patients 
ORDER BY id DESC 
LIMIT 20 OFFSET 0;

-- 示例2：优化患者注射记录查询
-- 优化前：SELECT * FROM injection_records WHERE patient_id = ?;
-- 优化后：
EXPLAIN SELECT 
    id, injection_time, injection_dosage, factor_type, 
    post_injection_activity, injection_site, notes 
FROM injection_records 
WHERE patient_id = ? 
ORDER BY injection_time DESC;

-- 示例3：优化患者留言查询（关联回复）
-- 优化前：使用子查询或N+1查询
-- 优化后：
EXPLAIN SELECT 
    pm.id, pm.patient_id, pm.content, pm.status, pm.created_at,
    dr.id as reply_id, dr.reply_content, dr.created_at as reply_time,
    d.name as doctor_name
FROM patient_messages pm
LEFT JOIN doctor_replies dr ON pm.id = dr.message_id
LEFT JOIN doctors d ON dr.doctor_id = d.id
WHERE pm.patient_id = ?
ORDER BY pm.created_at DESC;

-- =============================================================================
-- 性能监控查询
-- =============================================================================

-- 查询最慢的API端点
SELECT 
    api_endpoint,
    AVG(response_time_ms) as avg_response_time,
    MAX(response_time_ms) as max_response_time,
    COUNT(*) as request_count
FROM api_request_logs
WHERE created_at >= DATE_SUB(NOW(), INTERVAL 24 HOUR)
GROUP BY api_endpoint
ORDER BY avg_response_time DESC
LIMIT 10;

-- 查询最频繁的API端点
SELECT 
    api_endpoint,
    COUNT(*) as request_count,
    AVG(response_time_ms) as avg_response_time
FROM api_request_logs
WHERE created_at >= DATE_SUB(NOW(), INTERVAL 1 HOUR)
GROUP BY api_endpoint
ORDER BY request_count DESC
LIMIT 10;

-- 清理过期缓存（可设置定时任务）
DELETE FROM query_cache WHERE expires_at < NOW();

-- 清理旧日志（保留最近7天）
DELETE FROM api_request_logs WHERE created_at < DATE_SUB(NOW(), INTERVAL 7 DAY);
DELETE FROM slow_query_logs WHERE created_at < DATE_SUB(NOW(), INTERVAL 7 DAY);

-- =============================================================================
-- 索引使用情况检查
-- =============================================================================

-- 检查 patients 表索引
SHOW INDEX FROM patients;

-- 检查 injection_records 表索引
SHOW INDEX FROM injection_records;

-- 检查 patient_messages 表索引
SHOW INDEX FROM patient_messages;

-- 查询表大小（识别大表）
SELECT 
    table_name,
    table_rows,
    ROUND(data_length / 1024 / 1024, 2) as data_mb,
    ROUND(index_length / 1024 / 1024, 2) as index_mb
FROM information_schema.tables
WHERE table_schema = DATABASE()
ORDER BY data_length + index_length DESC;

-- =============================================================================
-- 优化提示
-- =============================================================================
-- 1. 定期运行 ANALYZE TABLE 更新索引统计信息
-- 2. 监控慢查询日志，识别需要优化的查询
-- 3. 避免使用 SELECT *，只查询需要的字段
-- 4. 使用 LIMIT 限制返回记录数
-- 5. 对频繁查询的字段添加索引，但避免过度索引
-- 6. 使用复合索引优化多条件查询
-- 7. 考虑使用查询缓存（如 Redis）减少数据库压力
-- =============================================================================

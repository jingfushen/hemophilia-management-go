-- 检查 patient_messages 表结构
DESCRIBE patient_messages;

-- 检查表是否有 gender 和 hemophilia_type 列
SELECT 
    COLUMN_NAME, 
    DATA_TYPE, 
    IS_NULLABLE, 
    COLUMN_DEFAULT
FROM INFORMATION_SCHEMA.COLUMNS 
WHERE TABLE_SCHEMA = 'hemophilia_db' 
  AND TABLE_NAME = 'patient_messages'
ORDER BY ORDINAL_POSITION;

-- 如果表中有 gender 或 hemophilia_type 列，需要删除它们
-- ALTER TABLE patient_messages DROP COLUMN IF EXISTS gender;
-- ALTER TABLE patient_messages DROP COLUMN IF EXISTS hemophilia_type;

-- 检查 department 列的数据类型
SHOW COLUMNS FROM patient_messages WHERE Field = 'department';

-- 如果 department 列是 enum 类型，需要改为 varchar
-- ALTER TABLE patient_messages MODIFY COLUMN department VARCHAR(50) NOT NULL COMMENT '咨询科室（血液内科/关节与运动医学科/康复科/普通外科/牙科/心理与精神科/神经内科或外科）';

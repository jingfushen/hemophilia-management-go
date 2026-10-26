-- 为 patient_messages 表添加 dicom_batch_id 字段
-- 用于关联患者上传的DICOM影像

-- 添加字段
ALTER TABLE patient_messages 
ADD COLUMN dicom_batch_id VARCHAR(64) DEFAULT NULL COMMENT 'DICOM影像批次ID' AFTER images;

-- 添加索引以提高查询效率
ALTER TABLE patient_messages 
ADD INDEX idx_dicom_batch_id (dicom_batch_id);

-- 验证字段是否添加成功
SHOW COLUMNS FROM patient_messages LIKE 'dicom_batch_id';

-- DICOM影像存储表
-- 用于存储患者上传的DICOM医学影像文件信息

-- 创建 patient_dicom_images 表
CREATE TABLE IF NOT EXISTS `patient_dicom_images` (
  `id` int(11) NOT NULL AUTO_INCREMENT COMMENT '记录ID',
  `patient_id` int(11) NOT NULL COMMENT '患者ID（外键）',
  `study_instance_uid` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'DICOM Study Instance UID',
  `series_instance_uid` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'DICOM Series Instance UID',
  `sop_instance_uid` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'DICOM SOP Instance UID',
  `folder_name` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '文件夹名称（上传时的文件夹名）',
  `file_name` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '原始文件名',
  `file_path` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '服务器存储路径',
  `file_size` bigint(20) DEFAULT 0 COMMENT '文件大小（字节）',
  `file_type` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT 'dicom' COMMENT '文件类型（dicom/jpg/png等）',
  `modality` varchar(16) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '影像模式（CT/MR/CR/DR/US等）',
  `patient_name_dicom` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'DICOM中的患者姓名',
  `study_date` date DEFAULT NULL COMMENT '检查日期',
  `study_description` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '检查描述',
  `series_description` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '序列描述',
  `institution_name` varchar(100) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '医疗机构名称',
  `upload_batch_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '上传批次ID（同一次上传的文件共用）',
  `status` enum('active','deleted') COLLATE utf8mb4_unicode_ci DEFAULT 'active' COMMENT '文件状态',
  `notes` text COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '备注说明',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP COMMENT '上传时间',
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  KEY `idx_patient_id` (`patient_id`),
  KEY `idx_study_instance_uid` (`study_instance_uid`),
  KEY `idx_upload_batch_id` (`upload_batch_id`),
  KEY `idx_created_at` (`created_at`),
  KEY `idx_modality` (`modality`),
  CONSTRAINT `patient_dicom_images_ibfk_1` FOREIGN KEY (`patient_id`) REFERENCES `patients` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='患者DICOM影像存储表';

-- 创建上传批次汇总视图
CREATE OR REPLACE VIEW `v_patient_dicom_batches` AS
SELECT 
    pdi.patient_id,
    pdi.upload_batch_id,
    pdi.folder_name,
    COUNT(*) as file_count,
    SUM(pdi.file_size) as total_size,
    MIN(pdi.modality) as modality,
    MIN(pdi.study_date) as study_date,
    MIN(pdi.study_description) as study_description,
    MIN(pdi.institution_name) as institution_name,
    MIN(pdi.created_at) as upload_time,
    p.name as patient_name
FROM patient_dicom_images pdi
LEFT JOIN patients p ON pdi.patient_id = p.id
WHERE pdi.status = 'active'
GROUP BY pdi.patient_id, pdi.upload_batch_id, pdi.folder_name
ORDER BY upload_time DESC;

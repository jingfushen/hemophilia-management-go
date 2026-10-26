-- hemophilia-go migration 202609010001
--
-- The executable migration is internal/migrations.  This file is the
-- reviewed DDL contract for operators and schema documentation; the Go
-- runner checks information_schema before every ALTER because MySQL 5.7 does
-- not support ADD/MODIFY ... IF NOT EXISTS.
--
-- All statements below are represented by the runner and should not be
-- applied as a blind batch to an existing database.

-- Existing-table additions:
-- ALTER TABLE `patient_messages`
--   ADD COLUMN `dicom_batch_id` VARCHAR(64) DEFAULT NULL
--   COMMENT 'DICOM影像批次ID' AFTER `images`;
-- ALTER TABLE `patient_messages`
--   ADD INDEX `idx_dicom_batch_id` (`dicom_batch_id`);
-- ALTER TABLE `injection_records`
--   ADD COLUMN `bleeding_site` VARCHAR(20) DEFAULT NULL
--   COMMENT '出血部位：肩、肘、腕、髋、膝、踝、髂腰肌、其他肌肉';
-- ALTER TABLE `injection_records`
--   ADD COLUMN `bleeding_side` VARCHAR(4) DEFAULT NULL
--   COMMENT '出血侧：左、右';
--
-- The runner appends '手术前预防' to the existing injection_site enum and
-- 'doctor' to the existing login_logs.user_type enum while preserving all
-- current values and column attributes.

CREATE TABLE IF NOT EXISTS `login_attempts` (
  `id` INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `identifier` VARCHAR(100) NOT NULL,
  `ip_address` VARCHAR(45) NOT NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `locked_until` DATETIME NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_identifier` (`identifier`),
  KEY `idx_created` (`created_at`),
  KEY `idx_identifier_created` (`identifier`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `patient_dicom_images` (
  `id` INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `patient_id` INT NOT NULL,
  `study_instance_uid` VARCHAR(128) DEFAULT NULL,
  `series_instance_uid` VARCHAR(128) DEFAULT NULL,
  `sop_instance_uid` VARCHAR(128) DEFAULT NULL,
  `folder_name` VARCHAR(255) DEFAULT NULL,
  `file_name` VARCHAR(255) NOT NULL,
  `file_path` VARCHAR(500) NOT NULL,
  `file_size` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `file_type` VARCHAR(50) NOT NULL DEFAULT 'dicom',
  `modality` VARCHAR(16) DEFAULT NULL,
  `patient_name_dicom` VARCHAR(100) DEFAULT NULL,
  `study_date` DATE DEFAULT NULL,
  `study_description` VARCHAR(255) DEFAULT NULL,
  `series_description` VARCHAR(255) DEFAULT NULL,
  `institution_name` VARCHAR(100) DEFAULT NULL,
  `upload_batch_id` VARCHAR(64) NOT NULL,
  `status` ENUM('active','deleted') NOT NULL DEFAULT 'active',
  `notes` TEXT DEFAULT NULL,
  `created_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_dicom_patient_id` (`patient_id`),
  KEY `idx_study_instance_uid` (`study_instance_uid`),
  KEY `idx_dicom_batch_id` (`upload_batch_id`),
  KEY `idx_dicom_created_at` (`created_at`),
  KEY `idx_modality` (`modality`),
  KEY `idx_dicom_patient_batch_status` (`patient_id`, `upload_batch_id`, `status`),
  CONSTRAINT `fk_patient_dicom_images_patient` FOREIGN KEY (`patient_id`)
    REFERENCES `patients` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Composite indexes used by patient timelines, messages and DICOM batches:
-- `injection_records` (`patient_id`, `injection_time`)
-- `patient_messages` (`patient_id`, `created_at`)
-- `patient_dicom_images` (`patient_id`, `upload_batch_id`, `status`)
-- `login_attempts` (`identifier`, `created_at`)

-- 注射记录表添加出血部位和出血侧字段
-- 当选择"出血后治疗"时记录出血的具体部位和左右侧

ALTER TABLE `injection_records`
    ADD COLUMN `bleeding_site` VARCHAR(20) DEFAULT NULL COMMENT '出血部位：肩、肘、腕、髋、膝、踝、髂腰肌、其他肌肉',
    ADD COLUMN `bleeding_side` VARCHAR(4) DEFAULT NULL COMMENT '出血侧：左、右';

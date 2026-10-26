-- 注意：为避免公开个人健康信息，本文件中的业务数据（INSERT 语句）已移除，仅保留表结构。
-- phpMyAdmin SQL Dump
-- version 5.2.1
-- https://www.phpmyadmin.net/
--
-- 主机： localhost
-- 生成日期： 2026-02-05 12:34:55
-- 服务器版本： 5.7.44
-- PHP 版本： 7.4.33

SET SQL_MODE = "NO_AUTO_VALUE_ON_ZERO";
START TRANSACTION;
SET time_zone = "+00:00";


/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;
/*!40101 SET @OLD_CHARACTER_SET_RESULTS=@@CHARACTER_SET_RESULTS */;
/*!40101 SET @OLD_COLLATION_CONNECTION=@@COLLATION_CONNECTION */;
/*!40101 SET NAMES utf8mb4 */;

--
-- 数据库： `hemophilia_db`
--

DELIMITER $$
--
-- 存储过程
--
CREATE DEFINER=`root`@`localhost` PROCEDURE `CalculateCurrentActivity` (IN `p_patient_id` INT, IN `p_injection_time` DATETIME, IN `p_injection_dosage` DECIMAL(8,2), OUT `p_calculated_activity` DECIMAL(5,2))   BEGIN
    DECLARE v_baseline_activity DECIMAL(5,2);
    DECLARE v_half_life DECIMAL(5,2);
    DECLARE v_recovery_rate DECIMAL(5,2);
    DECLARE v_weight DECIMAL(5,2);
    DECLARE v_last_injection_time DATETIME;
    DECLARE v_last_post_activity DECIMAL(5,2);
    DECLARE v_hours_diff DECIMAL(10,2);
    DECLARE v_decay_factor DECIMAL(10,4);
    
    SELECT 
        baseline_activity, 
        half_life, 
        recovery_rate, 
        weight
    INTO 
        v_baseline_activity, 
        v_half_life, 
        v_recovery_rate, 
        v_weight
    FROM patients 
    WHERE id = p_patient_id;
    
    SELECT 
        injection_time, 
        post_injection_activity
    INTO 
        v_last_injection_time, 
        v_last_post_activity
    FROM injection_records
    WHERE patient_id = p_patient_id
    ORDER BY injection_time DESC
    LIMIT 1;
    
    SET v_hours_diff = TIMESTAMPDIFF(MINUTE, v_last_injection_time, p_injection_time) / 60.0;
    
    SET v_decay_factor = POW(2, v_hours_diff / v_half_life);
    
    SET p_calculated_activity = 
        v_baseline_activity + 
        (p_injection_dosage * v_recovery_rate / v_weight) + 
        (v_last_post_activity / v_decay_factor) - 
        v_baseline_activity;
    
    IF p_calculated_activity > 100 THEN
        SET p_calculated_activity = 100;
    ELSEIF p_calculated_activity < 0 THEN
        SET p_calculated_activity = 0;
    END IF;
    
END$$

DELIMITER ;

-- --------------------------------------------------------

--
-- 表的结构 `admins`
--

CREATE TABLE `admins` (
  `id` int(11) NOT NULL COMMENT '管理员ID',
  `username` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '管理员账号',
  `password` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '密码',
  `name` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '管理员姓名',
  `role` enum('super_admin','doctor','nurse') COLLATE utf8mb4_unicode_ci DEFAULT 'doctor' COMMENT '角色',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='管理员表';

-- --------------------------------------------------------

--
-- 表的结构 `doctors`
--

CREATE TABLE `doctors` (
  `id` int(11) NOT NULL COMMENT '医生ID',
  `phone` varchar(11) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '手机号（登录账号）',
  `password` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '密码（哈希加密存储）',
  `name` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '医生姓名',
  `hospital` varchar(100) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '隶属医院',
  `department` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '科室',
  `status` tinyint(4) DEFAULT '1' COMMENT '账号状态（0=禁用，1=启用）',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP COMMENT '注册时间',
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='医生信息表';

-- --------------------------------------------------------

--
-- 表的结构 `doctor_replies`
--

CREATE TABLE `doctor_replies` (
  `id` int(11) NOT NULL COMMENT '回复ID',
  `message_id` int(11) NOT NULL COMMENT '关联的留言ID（外键）',
  `doctor_id` int(11) NOT NULL COMMENT '回复医生ID（外键）',
  `reply_content` text COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '回复内容',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP COMMENT '回复时间',
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='医生回复表';

-- --------------------------------------------------------

--
-- 表的结构 `injection_records`
--

CREATE TABLE `injection_records` (
  `id` int(11) NOT NULL COMMENT '记录ID',
  `patient_id` int(11) NOT NULL COMMENT '患者ID（外键）',
  `injection_time` datetime NOT NULL COMMENT '注射时间',
  `injection_dosage` decimal(8,2) NOT NULL COMMENT '注射剂量（IU）',
  `factor_type` enum('VIII','IX','VWF') COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '因子类型（VIII因子、IX因子、VWF）',
  `current_activity` decimal(5,2) DEFAULT NULL COMMENT '注射后当前活性（%）',
  `post_injection_activity` decimal(5,2) DEFAULT NULL COMMENT '注射后活性（%）',
  `injection_site` enum('规律性替代治疗','出血后治疗') COLLATE utf8mb4_unicode_ci DEFAULT '规律性替代治疗' COMMENT '注射部位（治疗类型）',
  `notes` text COLLATE utf8mb4_unicode_ci COMMENT '备注说明',
  `recorded_by` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '记录人员',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP COMMENT '记录创建时间',
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='注射记录表';

-- --------------------------------------------------------

--
-- 表的结构 `login_logs`
--

CREATE TABLE `login_logs` (
  `id` int(11) NOT NULL,
  `user_type` enum('patient','admin') COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '用户类型',
  `user_id` int(11) NOT NULL COMMENT '用户ID',
  `login_time` timestamp NULL DEFAULT CURRENT_TIMESTAMP COMMENT '登录时间',
  `ip_address` varchar(45) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT 'IP地址',
  `user_agent` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '浏览器信息',
  `status` enum('success','failed') COLLATE utf8mb4_unicode_ci DEFAULT 'success' COMMENT '登录状态'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='登录日志表';

--
-- 转存表中的数据 `login_logs`
--

-- --------------------------------------------------------

--
-- 表的结构 `patients`
--

CREATE TABLE `patients` (
  `id` int(11) NOT NULL COMMENT '患者ID',
  `phone` varchar(11) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '手机号（登录账号）',
  `password` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '密码（哈希加密存储）',
  `name` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '患者姓名',
  `gender` enum('male','female') COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '性别',
  `age` int(11) NOT NULL COMMENT '年龄',
  `hemophilia_type` enum('A','B','VWD') COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '血友病类型',
  `province` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '省份',
  `city` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '城市',
  `half_life` decimal(5,2) DEFAULT NULL COMMENT '半衰期（小时）',
  `recovery_rate` decimal(5,2) DEFAULT NULL COMMENT '回收率（%）',
  `inhibitor` tinyint(1) NOT NULL DEFAULT '0' COMMENT '是否有抑制物（0=无，1=有）',
  `baseline_activity` decimal(5,2) NOT NULL COMMENT '基础活性（%）',
  `weight` decimal(5,2) NOT NULL COMMENT '体重（kg）',
  `registration_date` timestamp NULL DEFAULT CURRENT_TIMESTAMP COMMENT '注册时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='患者信息表';

--
-- 转存表中的数据 `patients`
--

-- --------------------------------------------------------

--
-- 表的结构 `patient_activity`
--

CREATE TABLE `patient_activity` (
  `id` int(11) NOT NULL COMMENT '记录ID',
  `patient_id` int(11) NOT NULL COMMENT '患者ID（外键）',
  `current_activity` decimal(5,2) NOT NULL COMMENT '当前活性（%）',
  `measured_time` datetime NOT NULL COMMENT '测量时间',
  `measurement_method` enum('laboratory','estimate') COLLATE utf8mb4_unicode_ci DEFAULT 'laboratory' COMMENT '测量方式（实验室检测/估算）',
  `notes` varchar(255) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '备注',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP COMMENT '记录创建时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='患者当前活性表';

-- --------------------------------------------------------

--
-- 表的结构 `patient_messages`
--

CREATE TABLE `patient_messages` (
  `id` int(11) NOT NULL COMMENT '留言ID',
  `patient_id` int(11) DEFAULT NULL COMMENT '关联的患者ID（外键，可为空，支持游客留言）',
  `patient_name` varchar(50) COLLATE utf8mb4_unicode_ci DEFAULT NULL COMMENT '患者姓名',
  `phone` varchar(11) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '联系电话',
  `age` int(11) NOT NULL COMMENT '年龄',
  `province` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '省份',
  `city` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '城市',
  `antibody` enum('yes','no') COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '是否有抗体',
  `department` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '咨询科室（血液内科/关节与运动医学科/康复科/普通外科/牙科/心理与精神科/神经内科或外科）',
  `medical_insurance_type` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '医保类型',
  `content` text COLLATE utf8mb4_unicode_ci NOT NULL COMMENT '留言内容',
  `images` json DEFAULT NULL COMMENT '图片URL数组（JSON格式）',
  `status` enum('pending','replied','withdrawn') COLLATE utf8mb4_unicode_ci DEFAULT 'pending' COMMENT '留言状态（pending=待回复, replied=已回复, withdrawn=已撤回）',
  `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='患者留言表';

-- --------------------------------------------------------

--
-- 替换视图以便查看 `v_messages_with_replies`
-- （参见下面的实际视图）
--
CREATE TABLE `v_messages_with_replies` (
`message_id` int(11)
,`patient_id` int(11)
,`patient_name` varchar(50)
,`phone` varchar(11)
,`age` int(11)
,`province` varchar(50)
,`city` varchar(50)
,`antibody` enum('yes','no')
,`department` varchar(50)
,`medical_insurance_type` varchar(50)
,`content` text
,`images` json
,`status` enum('pending','replied')
,`message_created_at` timestamp
,`message_updated_at` timestamp
,`reply_id` int(11)
,`doctor_id` int(11)
,`doctor_name` varchar(50)
,`doctor_hospital` varchar(100)
,`doctor_department` varchar(50)
,`reply_content` text
,`reply_created_at` timestamp
);

-- --------------------------------------------------------

--
-- 替换视图以便查看 `v_patient_full_info`
-- （参见下面的实际视图）
--
CREATE TABLE `v_patient_full_info` (
`patient_id` int(11)
,`phone` varchar(11)
,`name` varchar(50)
,`gender` enum('male','female')
,`age` int(11)
,`hemophilia_type` enum('A','B','VWD')
,`half_life` decimal(5,2)
,`recovery_rate` decimal(5,2)
,`baseline_activity` decimal(5,2)
,`weight` decimal(5,2)
,`inhibitor` tinyint(1)
,`last_injection_id` int(11)
,`last_injection_time` datetime
,`last_injection_dosage` decimal(8,2)
,`last_factor_type` enum('VIII','IX','VWF')
,`last_post_activity` decimal(5,2)
,`latest_measured_activity` decimal(5,2)
,`latest_activity_time` datetime
);

-- --------------------------------------------------------

--
-- 视图结构 `v_messages_with_replies`
--
DROP TABLE IF EXISTS `v_messages_with_replies`;

CREATE ALGORITHM=UNDEFINED DEFINER=`root`@`localhost` SQL SECURITY DEFINER VIEW `v_messages_with_replies`  AS SELECT `pm`.`id` AS `message_id`, `pm`.`patient_id` AS `patient_id`, `pm`.`patient_name` AS `patient_name`, `pm`.`phone` AS `phone`, `pm`.`age` AS `age`, `pm`.`province` AS `province`, `pm`.`city` AS `city`, `pm`.`antibody` AS `antibody`, `pm`.`department` AS `department`, `pm`.`medical_insurance_type` AS `medical_insurance_type`, `pm`.`content` AS `content`, `pm`.`images` AS `images`, `pm`.`status` AS `status`, `pm`.`created_at` AS `message_created_at`, `pm`.`updated_at` AS `message_updated_at`, `dr`.`id` AS `reply_id`, `dr`.`doctor_id` AS `doctor_id`, `d`.`name` AS `doctor_name`, `d`.`hospital` AS `doctor_hospital`, `d`.`department` AS `doctor_department`, `dr`.`reply_content` AS `reply_content`, `dr`.`created_at` AS `reply_created_at` FROM ((`patient_messages` `pm` left join `doctor_replies` `dr` on((`pm`.`id` = `dr`.`message_id`))) left join `doctors` `d` on((`dr`.`doctor_id` = `d`.`id`))) ORDER BY `pm`.`created_at` DESC ;

-- --------------------------------------------------------

--
-- 视图结构 `v_patient_full_info`
--
DROP TABLE IF EXISTS `v_patient_full_info`;

CREATE ALGORITHM=UNDEFINED DEFINER=`root`@`localhost` SQL SECURITY DEFINER VIEW `v_patient_full_info`  AS SELECT `p`.`id` AS `patient_id`, `p`.`phone` AS `phone`, `p`.`name` AS `name`, `p`.`gender` AS `gender`, `p`.`age` AS `age`, `p`.`hemophilia_type` AS `hemophilia_type`, `p`.`half_life` AS `half_life`, `p`.`recovery_rate` AS `recovery_rate`, `p`.`baseline_activity` AS `baseline_activity`, `p`.`weight` AS `weight`, `p`.`inhibitor` AS `inhibitor`, `latest_inj`.`id` AS `last_injection_id`, `latest_inj`.`injection_time` AS `last_injection_time`, `latest_inj`.`injection_dosage` AS `last_injection_dosage`, `latest_inj`.`factor_type` AS `last_factor_type`, `latest_inj`.`post_injection_activity` AS `last_post_activity`, `latest_act`.`current_activity` AS `latest_measured_activity`, `latest_act`.`measured_time` AS `latest_activity_time` FROM ((`patients` `p` left join (select `ir`.`id` AS `id`,`ir`.`patient_id` AS `patient_id`,`ir`.`injection_time` AS `injection_time`,`ir`.`injection_dosage` AS `injection_dosage`,`ir`.`factor_type` AS `factor_type`,`ir`.`current_activity` AS `current_activity`,`ir`.`post_injection_activity` AS `post_injection_activity`,`ir`.`injection_site` AS `injection_site`,`ir`.`notes` AS `notes`,`ir`.`recorded_by` AS `recorded_by`,`ir`.`created_at` AS `created_at`,`ir`.`updated_at` AS `updated_at` from (`injection_records` `ir` join (select `injection_records`.`patient_id` AS `patient_id`,max(`injection_records`.`injection_time`) AS `max_time` from `injection_records` group by `injection_records`.`patient_id`) `latest` on(((`ir`.`patient_id` = `latest`.`patient_id`) and (`ir`.`injection_time` = `latest`.`max_time`))))) `latest_inj` on((`p`.`id` = `latest_inj`.`patient_id`))) left join (select `pa`.`id` AS `id`,`pa`.`patient_id` AS `patient_id`,`pa`.`current_activity` AS `current_activity`,`pa`.`measured_time` AS `measured_time`,`pa`.`measurement_method` AS `measurement_method`,`pa`.`notes` AS `notes`,`pa`.`created_at` AS `created_at` from (`patient_activity` `pa` join (select `patient_activity`.`patient_id` AS `patient_id`,max(`patient_activity`.`measured_time`) AS `max_time` from `patient_activity` group by `patient_activity`.`patient_id`) `latest` on(((`pa`.`patient_id` = `latest`.`patient_id`) and (`pa`.`measured_time` = `latest`.`max_time`))))) `latest_act` on((`p`.`id` = `latest_act`.`patient_id`))) ;

--
-- 转储表的索引
--

--
-- 表的索引 `admins`
--
ALTER TABLE `admins`
  ADD PRIMARY KEY (`id`),
  ADD UNIQUE KEY `username` (`username`);

--
-- 表的索引 `doctors`
--
ALTER TABLE `doctors`
  ADD PRIMARY KEY (`id`),
  ADD UNIQUE KEY `phone` (`phone`),
  ADD KEY `idx_phone` (`phone`),
  ADD KEY `idx_hospital` (`hospital`),
  ADD KEY `idx_department` (`department`);

--
-- 表的索引 `doctor_replies`
--
ALTER TABLE `doctor_replies`
  ADD PRIMARY KEY (`id`),
  ADD KEY `idx_message_id` (`message_id`),
  ADD KEY `idx_doctor_id` (`doctor_id`),
  ADD KEY `idx_created_at` (`created_at`);

--
-- 表的索引 `injection_records`
--
ALTER TABLE `injection_records`
  ADD PRIMARY KEY (`id`),
  ADD KEY `idx_patient_id` (`patient_id`),
  ADD KEY `idx_injection_time` (`injection_time`),
  ADD KEY `idx_patient_time` (`patient_id`,`injection_time`);

--
-- 表的索引 `login_logs`
--
ALTER TABLE `login_logs`
  ADD PRIMARY KEY (`id`);

--
-- 表的索引 `patients`
--
ALTER TABLE `patients`
  ADD PRIMARY KEY (`id`),
  ADD UNIQUE KEY `phone` (`phone`),
  ADD KEY `idx_phone` (`phone`),
  ADD KEY `idx_name` (`name`),
  ADD KEY `idx_province_city` (`province`,`city`),
  ADD KEY `idx_hemophilia_type` (`hemophilia_type`);

--
-- 表的索引 `patient_activity`
--
ALTER TABLE `patient_activity`
  ADD PRIMARY KEY (`id`),
  ADD KEY `idx_patient_id` (`patient_id`),
  ADD KEY `idx_measured_time` (`measured_time`);

--
-- 表的索引 `patient_messages`
--
ALTER TABLE `patient_messages`
  ADD PRIMARY KEY (`id`),
  ADD KEY `idx_patient_id` (`patient_id`),
  ADD KEY `idx_phone` (`phone`),
  ADD KEY `idx_status` (`status`),
  ADD KEY `idx_department` (`department`),
  ADD KEY `idx_created_at` (`created_at`);

--
-- 在导出的表使用AUTO_INCREMENT
--

--
-- 使用表AUTO_INCREMENT `admins`
--
ALTER TABLE `admins`
  MODIFY `id` int(11) NOT NULL AUTO_INCREMENT COMMENT '管理员ID';

--
-- 使用表AUTO_INCREMENT `doctors`
--
ALTER TABLE `doctors`
  MODIFY `id` int(11) NOT NULL AUTO_INCREMENT COMMENT '医生ID';

--
-- 使用表AUTO_INCREMENT `doctor_replies`
--
ALTER TABLE `doctor_replies`
  MODIFY `id` int(11) NOT NULL AUTO_INCREMENT COMMENT '回复ID';

--
-- 使用表AUTO_INCREMENT `injection_records`
--
ALTER TABLE `injection_records`
  MODIFY `id` int(11) NOT NULL AUTO_INCREMENT COMMENT '记录ID';

--
-- 使用表AUTO_INCREMENT `login_logs`
--
ALTER TABLE `login_logs`
  MODIFY `id` int(11) NOT NULL AUTO_INCREMENT, AUTO_INCREMENT=2;

--
-- 使用表AUTO_INCREMENT `patients`
--
ALTER TABLE `patients`
  MODIFY `id` int(11) NOT NULL AUTO_INCREMENT COMMENT '患者ID', AUTO_INCREMENT=2;

--
-- 使用表AUTO_INCREMENT `patient_activity`
--
ALTER TABLE `patient_activity`
  MODIFY `id` int(11) NOT NULL AUTO_INCREMENT COMMENT '记录ID';

--
-- 使用表AUTO_INCREMENT `patient_messages`
--
ALTER TABLE `patient_messages`
  MODIFY `id` int(11) NOT NULL AUTO_INCREMENT COMMENT '留言ID';

--
-- 限制导出的表
--

--
-- 限制表 `doctor_replies`
--
ALTER TABLE `doctor_replies`
  ADD CONSTRAINT `doctor_replies_ibfk_1` FOREIGN KEY (`message_id`) REFERENCES `patient_messages` (`id`) ON DELETE CASCADE ON UPDATE CASCADE,
  ADD CONSTRAINT `doctor_replies_ibfk_2` FOREIGN KEY (`doctor_id`) REFERENCES `doctors` (`id`) ON DELETE CASCADE ON UPDATE CASCADE;

--
-- 限制表 `injection_records`
--
ALTER TABLE `injection_records`
  ADD CONSTRAINT `injection_records_ibfk_1` FOREIGN KEY (`patient_id`) REFERENCES `patients` (`id`) ON DELETE CASCADE ON UPDATE CASCADE;

--
-- 限制表 `patient_activity`
--
ALTER TABLE `patient_activity`
  ADD CONSTRAINT `patient_activity_ibfk_1` FOREIGN KEY (`patient_id`) REFERENCES `patients` (`id`) ON DELETE CASCADE ON UPDATE CASCADE;

--
-- 限制表 `patient_messages`
--
ALTER TABLE `patient_messages`
  ADD CONSTRAINT `patient_messages_ibfk_1` FOREIGN KEY (`patient_id`) REFERENCES `patients` (`id`) ON DELETE SET NULL ON UPDATE CASCADE;
COMMIT;

/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;

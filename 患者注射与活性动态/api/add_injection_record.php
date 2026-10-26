<?php
/**
 * 添加注射记录 API
 * POST /api/add_injection_record.php
 * 
 * 请求参数:
 * - patient_id: 患者ID（必填）
 * - injection_time: 注射时间（必填，格式：Y-m-d H:i:s）
 * - injection_dosage: 注射剂量（必填，单位：IU）
 * - factor_type: 因子类型（必填，VIII/IX/VWF）
 * - post_injection_activity: 注射后活性（必填）
 * - injection_site: 注射部位/原因（必填）
 * - notes: 备注（可选）
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "message": "记录添加成功",
 *   "data": {
 *     "id": 1
 *   }
 * }
 */

// 动态确定 config.php 路径
if (file_exists(__DIR__ . '/../../api/includes/config.php')) {
    require_once __DIR__ . '/../../api/includes/config.php';
} else {
    require_once __DIR__ . '/../../../api/includes/config.php';
}

// 只允许 POST 请求
if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    jsonResponse(false, '请求方法不允许');
}

// 获取请求参数
$body = getRequestBody();

// 必填字段验证
$required_fields = ['patient_id', 'injection_time', 'injection_dosage', 'factor_type', 'post_injection_activity', 'injection_site'];
foreach ($required_fields as $field) {
    if (empty($body[$field]) && $body[$field] !== '0' && $body[$field] !== 0) {
        jsonResponse(false, "{$field} 不能为空");
    }
}

// 提取参数
$patient_id = intval($body['patient_id']);
$injection_time = $body['injection_time'];
$injection_dosage = floatval($body['injection_dosage']);
$factor_type = $body['factor_type'];
$post_injection_activity = floatval($body['post_injection_activity']);
$injection_site = $body['injection_site'];
$notes = !empty($body['notes']) ? $body['notes'] : null;

// 验证患者ID
if ($patient_id <= 0) {
    jsonResponse(false, '患者ID无效');
}

// 验证因子类型
$valid_types = ['VIII', 'IX', 'VWF'];
if (!in_array($factor_type, $valid_types)) {
    jsonResponse(false, '因子类型不正确');
}

// 验证注射部位
$valid_sites = ['规律性替代治疗', '出血后治疗', '手术前预防'];
if (!in_array($injection_site, $valid_sites)) {
    jsonResponse(false, '注射部位不正确');
}

// 出血部位和出血侧（仅"出血后治疗"时需要）
$bleeding_site = !empty($body['bleeding_site']) ? $body['bleeding_site'] : null;
$bleeding_side = !empty($body['bleeding_side']) ? $body['bleeding_side'] : null;

// 如果是出血后治疗，验证出血部位和出血侧
if ($injection_site === '出血后治疗') {
    $valid_bleeding_sites = ['肩', '肘', '腕', '髋', '膝', '踝', '髂腰肌', '其他肌肉'];
    if ($bleeding_site && !in_array($bleeding_site, $valid_bleeding_sites)) {
        jsonResponse(false, '出血部位不正确');
    }
    $valid_bleeding_sides = ['左', '右'];
    if ($bleeding_side && !in_array($bleeding_side, $valid_bleeding_sides)) {
        jsonResponse(false, '出血侧不正确');
    }
}

try {
    $db = getDBConnection();
    
    // 检查患者是否存在
    $checkStmt = $db->prepare("SELECT id FROM patients WHERE id = ?");
    $checkStmt->execute([$patient_id]);
    if (!$checkStmt->fetch()) {
        jsonResponse(false, '患者不存在');
    }
    
    // 插入注射记录
    $insertStmt = $db->prepare("INSERT INTO injection_records 
        (patient_id, injection_time, injection_dosage, factor_type, post_injection_activity, injection_site, bleeding_site, bleeding_side, notes, created_at, updated_at)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())");
    
    $insertStmt->execute([
        $patient_id,
        $injection_time,
        $injection_dosage,
        $factor_type,
        $post_injection_activity,
        $injection_site,
        $bleeding_site,
        $bleeding_side,
        $notes
    ]);
    
    $record_id = $db->lastInsertId();
    
    jsonResponse(true, '记录添加成功', ['id' => $record_id]);
    
} catch (PDOException $e) {
    error_log('添加注射记录错误: ' . $e->getMessage());
    jsonResponse(false, '添加失败，请稍后重试');
}

<?php
/**
 * 删除注射记录 API
 * POST /api/delete_injection_record.php
 * 
 * 请求参数:
 * - record_id: 记录ID（必填）
 * - patient_id: 患者ID（必填，用于验证权限）
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "message": "记录删除成功"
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
if (empty($body['record_id']) || empty($body['patient_id'])) {
    jsonResponse(false, '记录ID和患者ID不能为空');
}

$record_id = intval($body['record_id']);
$patient_id = intval($body['patient_id']);

// 验证ID
if ($record_id <= 0 || $patient_id <= 0) {
    jsonResponse(false, 'ID无效');
}

try {
    $db = getDBConnection();
    
    // 检查记录是否存在且属于该患者
    $checkStmt = $db->prepare("SELECT id FROM injection_records WHERE id = ? AND patient_id = ?");
    $checkStmt->execute([$record_id, $patient_id]);
    if (!$checkStmt->fetch()) {
        jsonResponse(false, '记录不存在或无权限删除');
    }
    
    // 删除记录
    $deleteStmt = $db->prepare("DELETE FROM injection_records WHERE id = ? AND patient_id = ?");
    $deleteStmt->execute([$record_id, $patient_id]);
    
    jsonResponse(true, '记录删除成功');
    
} catch (PDOException $e) {
    error_log('删除注射记录错误: ' . $e->getMessage());
    jsonResponse(false, '删除失败，请稍后重试');
}

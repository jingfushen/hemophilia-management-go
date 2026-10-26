<?php
/**
 * 撤回留言 API
 * POST /api/retract_message.php
 * 
 * 请求参数:
 * - message_id: 留言ID（必填）
 * - patient_id: 患者ID（必填）
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "message": "撤回成功"
 * }
 */

header('Access-Control-Allow-Origin: *');
header('Access-Control-Allow-Methods: POST, OPTIONS');
header('Access-Control-Allow-Headers: Content-Type');
header('Content-Type: application/json; charset=utf-8');

if ($_SERVER['REQUEST_METHOD'] === 'OPTIONS') {
    http_response_code(200);
    exit();
}

// 动态确定 config.php 路径
if (file_exists(__DIR__ . '/../../api/includes/config.php')) {
    require_once __DIR__ . '/../../api/includes/config.php';
} else {
    require_once __DIR__ . '/../../../api/includes/config.php';
}

if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    jsonResponse(false, '请求方法不允许');
}

// 获取请求参数
$body = getRequestBody();

// 调试日志
error_log('retract_message.php - 接收到的参数: ' . json_encode($body));

$message_id = isset($body['message_id']) ? intval($body['message_id']) : 0;
$patient_id = isset($body['patient_id']) ? intval($body['patient_id']) : 0;

if ($message_id <= 0) {
    error_log('retract_message.php - message_id 验证失败: ' . json_encode($body));
    jsonResponse(false, '留言ID不能为空');
}

if ($patient_id <= 0) {
    error_log('retract_message.php - patient_id 验证失败: ' . json_encode($body));
    jsonResponse(false, '患者ID不能为空');
}

try {
    $db = getDBConnection();
    
    // 查询留言记录
    $stmt = $db->prepare("SELECT id, patient_id, status FROM patient_messages WHERE id = ? AND patient_id = ?");
    $stmt->execute([$message_id, $patient_id]);
    $message = $stmt->fetch();
    
    error_log('retract_message.php - 查询结果: ' . json_encode($message));
    
    if (!$message) {
        jsonResponse(false, '留言记录不存在');
    }
    
    // 只有状态为 pending 的留言可以撤回
    if ($message['status'] !== 'pending') {
        jsonResponse(false, '只有待回复的留言可以撤回');
    }
    
    // 直接删除留言记录
    $stmt = $db->prepare("DELETE FROM patient_messages WHERE id = ? AND patient_id = ?");
    $result = $stmt->execute([$message_id, $patient_id]);
    
    error_log('retract_message.php - 删除结果: ' . json_encode(['affected' => $stmt->rowCount(), 'success' => $result]));
    
    jsonResponse(true, '撤回成功');
    
} catch (PDOException $e) {
    error_log('撤回留言错误: ' . $e->getMessage());
    jsonResponse(false, '撤回失败，请稍后重试');
}

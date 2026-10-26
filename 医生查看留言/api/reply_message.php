<?php
/**
 * 医生回复留言 API
 * POST /api/reply_message.php
 * 
 * 请求参数:
 * - message_id: 留言ID
 * - doctor_id: 医生ID
 * - reply_content: 回复内容
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "message": "回复成功",
 *   "data": {
 *     "reply_id": 1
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
$required_fields = [
    'message_id' => '留言ID',
    'doctor_id' => '医生ID',
    'reply_content' => '回复内容'
];

foreach ($required_fields as $field => $label) {
    if (empty($body[$field])) {
        jsonResponse(false, $label . '不能为空');
    }
}

$message_id = intval($body['message_id']);
$doctor_id = intval($body['doctor_id']);
$reply_content = trim($body['reply_content']);

try {
    $db = getDBConnection();
    
    // 检查留言是否存在
    $stmt = $db->prepare("SELECT id, status FROM patient_messages WHERE id = ?");
    $stmt->execute([$message_id]);
    $message = $stmt->fetch();
    
    if (!$message) {
        jsonResponse(false, '留言不存在');
    }
    
    // 检查是否已经回复
    if ($message['status'] === 'replied') {
        jsonResponse(false, '该留言已回复');
    }
    
    // 检查医生是否存在
    $stmt = $db->prepare("SELECT id FROM doctors WHERE id = ?");
    $stmt->execute([$doctor_id]);
    $doctor = $stmt->fetch();
    
    if (!$doctor) {
        jsonResponse(false, '医生不存在');
    }
    
    // 开始事务ari
    $db->beginTransaction();
    
    // 插入回复
    $stmt = $db->prepare("
        INSERT INTO doctor_replies 
        (message_id, doctor_id, reply_content, created_at)
        VALUES 
        (?, ?, ?, NOW())
    ");
    $stmt->execute([$message_id, $doctor_id, $reply_content]);
    $reply_id = $db->lastInsertId();
    
    // 更新留言状态
    $stmt = $db->prepare("
        UPDATE patient_messages 
        SET status = 'replied', updated_at = NOW()
        WHERE id = ?
    ");
    $stmt->execute([$message_id]);
    
    // 提交事务
    $db->commit();
    
    jsonResponse(true, '回复成功', [
        'reply_id' => $reply_id
    ]);
    
} catch (PDOException $e) {
    if (isset($db) && $db->inTransaction()) {
        $db->rollBack();
    }
    error_log('回复留言错误: ' . $e->getMessage());
    jsonResponse(false, '回复失败，请稍后重试');
}

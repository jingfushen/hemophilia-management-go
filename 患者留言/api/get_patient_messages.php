<?php
/**
 * 获取患者自己的留言列表 API（患者端）
 * GET /api/get_patient_messages.php
 * 
 * 查询参数:
 * - patient_id: 患者ID（必填）
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "data": [...]
 * }
 * 
 * 失败响应:
 * {
 *   "success": false,
 *   "message": "错误信息"
 * }
 */

// 动态确定 config.php 路径
if (file_exists(__DIR__ . '/../../api/includes/config.php')) {
    require_once __DIR__ . '/../../api/includes/config.php';
} else {
    require_once __DIR__ . '/../../../api/includes/config.php';
}

// 只允许 GET 请求
if ($_SERVER['REQUEST_METHOD'] !== 'GET') {
    jsonResponse(false, '请求方法不允许');
}

// 获取患者ID
$patient_id = isset($_GET['patient_id']) ? intval($_GET['patient_id']) : 0;

if ($patient_id <= 0) {
    jsonResponse(false, '患者ID不能为空');
}

try {
    $db = getDBConnection();
    
    // 查询该患者的所有留言
    $sql = "
        SELECT 
            pm.id,
            pm.patient_id,
            pm.patient_name,
            pm.phone,
            pm.age,
            pm.province,
            pm.city,
            pm.antibody,
            pm.department,
            pm.medical_insurance_type,
            pm.content,
            pm.images,
            pm.dicom_batch_id,
            pm.status,
            pm.created_at,
            pm.updated_at,
            dr.id as reply_id,
            dr.reply_content,
            dr.created_at as reply_created_at,
            d.name as doctor_name,
            d.hospital as doctor_hospital
        FROM patient_messages pm
        LEFT JOIN doctor_replies dr ON pm.id = dr.message_id
        LEFT JOIN doctors d ON dr.doctor_id = d.id
        WHERE pm.patient_id = ?
        ORDER BY pm.created_at DESC
    ";
    
    $stmt = $db->prepare($sql);
    $stmt->execute([$patient_id]);
    $messages = $stmt->fetchAll();
    
    // 处理数据格式
    $formatted_messages = [];
    foreach ($messages as $msg) {
        $formatted_msg = [
            'id' => intval($msg['id']),
            'patient_id' => $msg['patient_id'] ? intval($msg['patient_id']) : null,
            'patient_name' => $msg['patient_name'],
            'phone' => $msg['phone'],
            'age' => intval($msg['age']),
            'province' => $msg['province'],
            'city' => $msg['city'],
            'antibody' => $msg['antibody'],
            'department' => $msg['department'],
            'medical_insurance_type' => $msg['medical_insurance_type'],
            'content' => $msg['content'],
            'images' => $msg['images'] ? json_decode($msg['images'], true) : [],
            'dicom_batch_id' => isset($msg['dicom_batch_id']) ? $msg['dicom_batch_id'] : null,
            'status' => $msg['status'],
            'created_at' => $msg['created_at'],
            'updated_at' => $msg['updated_at']
        ];
        
        // 如果有回复，添加回复信息
        if ($msg['reply_id']) {
            $formatted_msg['reply'] = [
                'id' => intval($msg['reply_id']),
                'content' => $msg['reply_content'],
                'doctor_name' => $msg['doctor_name'],
                'doctor_hospital' => $msg['doctor_hospital'],
                'created_at' => $msg['reply_created_at']
            ];
        }
        
        $formatted_messages[] = $formatted_msg;
    }
    
    jsonResponse(true, '获取成功', $formatted_messages);
    
} catch (PDOException $e) {
    error_log('获取患者留言列表错误: ' . $e->getMessage());
    jsonResponse(false, '获取失败，请稍后重试');
}

<?php
/**
 * 患者提交留言 API
 * POST /api/submit_message.php
 * 
 * 请求参数:
 * - patient_name: 患者姓名
 * - phone: 联系电话
 * - age: 年龄
 * - province: 省份
 * - city: 城市
 * - antibody: 是否有抗体 (yes/no)
 * - department: 咨询科室 (血液内科/关节与运动医学科/康复科/普通外科/牙科/心理与精神科/神经内科或外科)
 * - medical_insurance_type: 医保类型
 * - content: 留言内容
 * - images: 图片URL数组（可选，JSON格式）
 * - patient_id: 患者ID（可选，已登录患者）
 * - dicom_batch_id: DICOM影像批次ID（可选）
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "message": "留言提交成功",
 *   "data": {
 *     "message_id": 1
 *   }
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

// 只允许 POST 请求
if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    jsonResponse(false, '请求方法不允许');
}

// 动态设置上传大小限制（覆盖php.ini）
ini_set('upload_max_filesize', '1024M');
ini_set('post_max_size', '1024M');
ini_set('max_input_time', 300);

// 获取请求参数
$body = getRequestBody();

// 必填字段验证
$required_fields = [
    'patient_name' => '患者姓名',
    'phone' => '联系电话',
    'age' => '年龄',
    'province' => '省份',
    'city' => '城市',
    'antibody' => '抗体情况',
    'department' => '咨询科室',
    'medical_insurance_type' => '医保类型',
    'content' => '留言内容'
];

foreach ($required_fields as $field => $label) {
    if (empty($body[$field])) {
        jsonResponse(false, $label . '不能为空');
    }
}

// 验证手机号格式
if (!preg_match('/^1[3-9]\d{9}$/', $body['phone'])) {
    jsonResponse(false, '手机号格式不正确');
}

// 验证年龄
$age = intval($body['age']);
if ($age < 0 || $age > 120) {
    jsonResponse(false, '年龄必须在0-120之间');
}

// 验证抗体
if (!in_array($body['antibody'], ['yes', 'no'])) {
    jsonResponse(false, '抗体参数不正确');
}

// 验证科室
$valid_departments = ['血液内科', '关节与运动医学科', '康复科', '普通外科', '牙科', '心理与精神科', '神经内科或外科'];
if (!in_array($body['department'], $valid_departments)) {
    jsonResponse(false, '科室参数不正确');
}

// 处理图片数据
$images = null;
if (!empty($body['images']) && is_array($body['images'])) {
    $images = json_encode($body['images'], JSON_UNESCAPED_UNICODE);
}

// 获取患者ID（如果已登录）
$patient_id = null;
if (!empty($body['patient_id'])) {
    $patient_id = intval($body['patient_id']);
}

// 获取DICOM批次ID（如果有上传影像）
$dicom_batch_id = null;
if (!empty($body['dicom_batch_id'])) {
    $dicom_batch_id = trim($body['dicom_batch_id']);
}

try {
    $db = getDBConnection();
    
    // 检查并添加 dicom_batch_id 字段（如果不存在）
    try {
        $db->exec("ALTER TABLE patient_messages ADD COLUMN dicom_batch_id VARCHAR(64) DEFAULT NULL COMMENT 'DICOM影像批次ID' AFTER images");
    } catch (PDOException $e) {
        // 字段已存在，忽略错误
    }
    
    // 插入留言数据
    $stmt = $db->prepare("
        INSERT INTO patient_messages 
        (patient_id, patient_name, phone, age, province, city, 
         antibody, department, medical_insurance_type, content, images, dicom_batch_id, status, created_at)
        VALUES 
        (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', NOW())
    ");
    
    $stmt->execute([
        $patient_id,
        htmlspecialchars(trim($body['patient_name'])),
        $body['phone'],
        $age,
        htmlspecialchars(trim($body['province'])),
        htmlspecialchars(trim($body['city'])),
        $body['antibody'],
        $body['department'],
        htmlspecialchars(trim($body['medical_insurance_type'])),
        htmlspecialchars(trim($body['content'])),
        $images,
        $dicom_batch_id
    ]);
    
    $message_id = $db->lastInsertId();
    
    jsonResponse(true, '留言提交成功，医生会尽快回复', [
        'message_id' => $message_id
    ]);
    
} catch (PDOException $e) {
    error_log('提交留言错误: ' . $e->getMessage());
    jsonResponse(false, '提交失败，请稍后重试');
}

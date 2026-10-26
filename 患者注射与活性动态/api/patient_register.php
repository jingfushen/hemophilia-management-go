<?php
/**
 * 患者注册 API
 * POST /api/patient_register.php
 * 
 * 请求参数:
 * - phone: 手机号（必填）
 * - password: 密码（必填，至少6位）
 * - name: 姓名（必填）
 * - gender: 性别（必填，male/female）
 * - age: 年龄（必填，0-120）
 * - hemophilia_type: 血友病类型（必填，A/B/VWD）
 * - province: 省份（必填）
 * - city: 城市（必填）
 * - half_life: 半衰期（可选）
 * - recovery_rate: 回收率（可选）
 * - inhibitor: 抑制物（必填，0/1）
 * - baseline_activity: 基础活性（必填，0-100）
 * - weight: 体重（必填，0-300）
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "message": "注册成功",
 *   "data": {
 *     "id": 1,
 *     "phone": "13800138001",
 *     "name": "张三"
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

// 获取请求参数
$body = getRequestBody();

// 必填字段验证
$requiredFields = ['phone', 'password', 'name', 'gender', 'age', 'hemophilia_type', 'province', 'city', 'inhibitor', 'baseline_activity', 'weight'];
foreach ($requiredFields as $field) {
    if (empty($body[$field]) && $body[$field] !== '0' && $body[$field] !== 0) {
        jsonResponse(false, "{$field} 不能为空");
    }
}

// 提取参数
$phone = trim($body['phone']);
$password = $body['password'];
$name = trim($body['name']);
$gender = $body['gender'];
$age = intval($body['age']);
$hemophilia_type = $body['hemophilia_type'];
$province = trim($body['province']);
$city = trim($body['city']);
$half_life = !empty($body['half_life']) ? floatval($body['half_life']) : null;
$recovery_rate = !empty($body['recovery_rate']) ? floatval($body['recovery_rate']) : null;
$inhibitor = intval($body['inhibitor']);
$baseline_activity = floatval($body['baseline_activity']);
$weight = floatval($body['weight']);

// 验证手机号格式
if (!preg_match('/^1[3-9]\d{9}$/', $phone)) {
    jsonResponse(false, '手机号格式不正确');
}

// 验证密码长度
if (strlen($password) < 6) {
    jsonResponse(false, '密码长度至少6位');
}

// 验证年龄范围
if ($age < 0 || $age > 120) {
    jsonResponse(false, '年龄必须在0-120之间');
}

// 验证血友病类型
$validTypes = ['A', 'B', 'VWD'];
if (!in_array($hemophilia_type, $validTypes)) {
    jsonResponse(false, '血友病类型不正确');
}

// 验证基础活性范围
if ($baseline_activity < 0 || $baseline_activity > 100) {
    jsonResponse(false, '基础活性必须在0-100之间');
}

// 验证体重范围
if ($weight < 0 || $weight > 300) {
    jsonResponse(false, '体重必须在0-300之间');
}

try {
    $db = getDBConnection();
    
    // 检查手机号是否已存在
    $checkStmt = $db->prepare("SELECT id FROM patients WHERE phone = ?");
    $checkStmt->execute([$phone]);
    if ($checkStmt->fetch()) {
        jsonResponse(false, '该手机号已被注册');
    }
    
    // 对密码进行哈希加密
    $hashedPassword = password_hash($password, PASSWORD_DEFAULT);
    
    // 设置默认值（如果未提供）
    if ($half_life === null) {
        // 根据血友病类型设置默认半衰期
        $half_life = ($hemophilia_type === 'B') ? 24.0 : 12.0;
    }
    
    if ($recovery_rate === null) {
        // 根据血友病类型设置默认回收率
        $recovery_rate = ($hemophilia_type === 'B') ? 100.0 : 200.0;
    }
    
    // 插入患者数据
    $insertStmt = $db->prepare("
        INSERT INTO patients (
            phone, password, name, gender, age, 
            hemophilia_type, province, city, half_life, recovery_rate, 
            inhibitor, baseline_activity, weight, registration_date
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW())
    ");
    
    $insertStmt->execute([
        $phone,
        $hashedPassword,
        $name,
        $gender,
        $age,
        $hemophilia_type,
        $province,
        $city,
        $half_life,
        $recovery_rate,
        $inhibitor,
        $baseline_activity,
        $weight
    ]);
    
    // 获取新插入的患者ID
    $patientId = $db->lastInsertId();
    
    // 记录注册日志
    $logStmt = $db->prepare("
        INSERT INTO login_logs (user_type, user_id, ip_address, user_agent, status) 
        VALUES (?, ?, ?, ?, ?)
    ");
    $logStmt->execute([
        'patient',
        $patientId,
        $_SERVER['REMOTE_ADDR'] ?? '',
        $_SERVER['HTTP_USER_AGENT'] ?? '',
        'success'
    ]);
    
    // 返回成功响应
    jsonResponse(true, '注册成功', [
        'id' => $patientId,
        'phone' => $phone,
        'name' => $name
    ]);
    
} catch (PDOException $e) {
    // 记录错误日志
    error_log('患者注册错误: ' . $e->getMessage());
    jsonResponse(false, '注册失败，请稍后重试');
}

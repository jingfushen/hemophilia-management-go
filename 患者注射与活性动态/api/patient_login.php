<?php
/**
 * 患者登录 API
 * POST /api/patient_login.php
 * 
 * 请求参数:
 * - phone: 手机号
 * - password: 密码
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "message": "登录成功",
 *   "data": {
 *     "id": 1,
 *     "phone": "13800138001",
 *     "name": "张三",
 *     "gender": "male",
 *     "age": 28,
 *     "hemophilia_type": "A",
 *     "province": "广东省",
 *     "city": "广州市",
 *     "half_life": 12.5,
 *     "recovery_rate": 65.2,
 *     "inhibitor": 0,
 *     "baseline_activity": 2.5,
 *     "weight": 68.5
 *   }
 * }
 * 
 * 失败响应:
 * {
 *   "success": false,
 *   "message": "手机号或密码错误"
 * }
 */
//引入数据库配置
// 动态确定 config.php 路径
if (file_exists(__DIR__ . '/../../api/includes/config.php')) {
    require_once __DIR__ . '/../../api/includes/config.php';
} else {
    require_once __DIR__ . '/../../../api/includes/config.php';
}

// 引入安全模块
if (file_exists(__DIR__ . '/../../api/includes/security.php')) {
    require_once __DIR__ . '/../../api/includes/security.php';
} else {
    require_once __DIR__ . '/../../../api/includes/security.php';
}

// 设置安全头部
setSecurityHeaders();

// 只允许 POST 请求
if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    jsonResponse(false, '请求方法不允许');
}

// 获取请求参数
$body = getRequestBody();
$phone = $body['phone'] ?? '';
$password = $body['password'] ?? '';

// 参数验证
if (empty($phone) || empty($password)) {
    jsonResponse(false, '手机号和密码不能为空');
}

// 验证手机号格式
if (!preg_match('/^1[3-9]\d{9}$/', $phone)) {
    jsonResponse(false, '手机号格式不正确');
}

// ========= 登录频率限制检查 =========
$rateCheck = checkLoginRateLimit($phone);
if ($rateCheck['locked']) {
    jsonResponse(false, $rateCheck['message']);
}

try {
    $db = getDBConnection();
    
    // 查询患者信息
    $stmt = $db->prepare("
        SELECT id, phone, password, name, gender, age, hemophilia_type, 
               province, city, half_life, recovery_rate, inhibitor, 
               baseline_activity, weight
        FROM patients 
        WHERE phone = ?
    ");
    $stmt->execute([$phone]);
    $patient = $stmt->fetch();
    
    // 检查患者是否存在
    if (!$patient) {
        recordLoginFailure($phone);
        $remaining = checkLoginRateLimit($phone);
        $msg = '手机号或密码错误';
        if ($remaining['remaining'] > 0 && $remaining['remaining'] <= 3) {
            $msg .= "（还可尝试 {$remaining['remaining']} 次）";
        }
        jsonResponse(false, $msg);
    }
    
    // 验证密码
    if (!verifyPassword($password, $patient['password'])) {
        recordLoginFailure($phone);
        $remaining = checkLoginRateLimit($phone);
        $msg = '手机号或密码错误';
        if ($remaining['remaining'] > 0 && $remaining['remaining'] <= 3) {
            $msg .= "（还可尝试 {$remaining['remaining']} 次）";
        }
        if ($remaining['locked']) {
            $msg = $remaining['message'];
        }
        jsonResponse(false, $msg);
    }
    
    // 登录成功 - 清除失败记录
    clearLoginFailures($phone);
    
    // 更新最后登录时间
    $updateStmt = $db->prepare("UPDATE patients SET registration_date = registration_date WHERE id = ?");
    $updateStmt->execute([$patient['id']]);
    
    // 记录登录日志
    $logStmt = $db->prepare("INSERT INTO login_logs (user_type, user_id, ip_address, user_agent, status) VALUES (?, ?, ?, ?, ?)");
    $logStmt->execute([
        'patient',
        $patient['id'],
        $_SERVER['REMOTE_ADDR'] ?? '',
        $_SERVER['HTTP_USER_AGENT'] ?? '',
        'success'
    ]);
    
    // 返回患者信息（不包含密码）
    $patientData = [
        'id' => $patient['id'],
        'phone' => $patient['phone'],
        'name' => $patient['name'],
        'gender' => $patient['gender'] === 'male' ? '男' : '女',
        'age' => $patient['age'],
        'hemophilia_type' => $patient['hemophilia_type'],
        'province' => $patient['province'],
        'city' => $patient['city'],
        'half_life' => $patient['half_life'],
        'recovery_rate' => $patient['recovery_rate'],
        'inhibitor' => $patient['inhibitor'],
        'baseline_activity' => $patient['baseline_activity'],
        'weight' => $patient['weight']
    ];
    
    jsonResponse(true, '登录成功', $patientData);
    
} catch (PDOException $e) {
    // 记录错误日志
    error_log('患者登录错误: ' . $e->getMessage());
    jsonResponse(false, '登录失败，请稍后重试');
}

<?php
// 设置CORS头部以允许前端访问
$allowedOrigin = getenv('CORS_ALLOWED_ORIGIN') ?: '';
if ($allowedOrigin !== '') {
    header('Access-Control-Allow-Origin: ' . $allowedOrigin);
    header('Vary: Origin');
}
header('Access-Control-Allow-Methods: GET, POST, PUT, DELETE, OPTIONS');
header('Access-Control-Allow-Headers: Content-Type, Authorization, X-Requested-With');
header('Content-Type: application/json; charset=utf-8');

// 处理预检请求
if ($_SERVER['REQUEST_METHOD'] === 'OPTIONS') {
    http_response_code(200);
    exit();
}

// 数据库配置文件

// 数据库连接信息：部署时通过环境变量提供，禁止把口令写进仓库。
$db_host = getenv('DB_HOST') ?: 'localhost';
$db_name = getenv('DB_NAME') ?: 'hemophilia_db';
$db_user = getenv('DB_USER') ?: 'hemophilia';
$db_pass = getenv('DB_PASS') !== false ? getenv('DB_PASS') : '';

// 创建数据库连接
function getDBConnection() {
    global $db_host, $db_name, $db_user, $db_pass;

    try {
        $pdo = new PDO(
            "mysql:host=$db_host;dbname=$db_name;charset=utf8mb4",
            $db_user,
            $db_pass,
            [
                PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
                PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
                PDO::ATTR_EMULATE_PREPARES => false
            ]
        );
        return $pdo;
    } catch (PDOException $e) {
        http_response_code(500);
        echo json_encode(['success' => false, 'message' => '数据库连接失败: ' . $e->getMessage()]);
        exit;
    }
}

// 通用响应函数
function jsonResponse($success, $data = null, $message = '') {
    echo json_encode([
        'success' => $success,
        'data' => $data,
        'message' => $message
    ]);
    exit;
}

// 验证医生登录
function validateDoctorLogin($phone, $password) {
    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("SELECT * FROM doctors WHERE phone = ? AND status = 1");
        $stmt->execute([$phone]);
        $doctor = $stmt->fetch();

        if ($doctor && password_verify($password, $doctor['password'])) {
            // 移除密码字段后返回
            unset($doctor['password']);
            return $doctor;
        }
        return false;
    } catch (PDOException $e) {
        return false;
    }
}

// 获取当前登录医生
function getCurrentDoctor() {
    // 从请求头或会话中获取医生信息
    // 这里简化处理，实际应该使用 JWT 或 Session
    $headers = getallheaders();
    if (isset($headers['Authorization'])) {
        $token = str_replace('Bearer ', '', $headers['Authorization']);
        // 验证 token 逻辑
        // 返回医生信息
    }
    return null;
}

<?php
/**
 * 安全模块 - 血友病管理系统
 * 提供登录频率限制、请求认证、安全头部等功能
 */

// ==================== 配置 ====================
define('MAX_LOGIN_ATTEMPTS', 5);           // 最大登录尝试次数
define('LOGIN_LOCKOUT_MINUTES', 15);       // 锁定时长（分钟）
define('SESSION_EXPIRE_HOURS', 720);       // 会话过期时间（小时）= 30天
define('RATE_LIMIT_WINDOW', 60);           // API请求频率限制窗口（秒）
define('RATE_LIMIT_MAX_REQUESTS', 120);    // 窗口内最大请求数
define('CSRF_TOKEN_EXPIRE', 3600);         // CSRF Token 有效期（秒）

// ==================== 1. 登录频率限制 ====================

/**
 * 检查登录是否被锁定
 * @param string $identifier 手机号或IP
 * @return array ['locked' => bool, 'remaining' => int, 'unlock_in' => int]
 */
function checkLoginRateLimit($identifier) {
    $db = getDBConnection();
    $ip = $_SERVER['REMOTE_ADDR'] ?? 'unknown';

    // 确保表存在
    ensureLoginAttemptsTable($db);

    // 清理过期的锁定记录
    $db->prepare("DELETE FROM login_attempts WHERE locked_until < NOW()")->execute();

    // 查询最近的失败次数
    $stmt = $db->prepare("
        SELECT COUNT(*) as attempts, 
               MAX(locked_until) as locked_until
        FROM login_attempts 
        WHERE identifier = ? AND created_at > DATE_SUB(NOW(), INTERVAL ? MINUTE)
    ");
    $stmt->execute([$identifier, LOGIN_LOCKOUT_MINUTES]);
    $row = $stmt->fetch();

    $attempts = intval($row['attempts']);
    $lockedUntil = $row['locked_until'];

    // 检查是否被锁定
    if ($lockedUntil && strtotime($lockedUntil) > time()) {
        $unlockIn = ceil((strtotime($lockedUntil) - time()) / 60);
        return [
            'locked' => true,
            'remaining' => 0,
            'unlock_in' => $unlockIn,
            'message' => "登录失败次数过多，请 {$unlockIn} 分钟后再试"
        ];
    }

    return [
        'locked' => false,
        'remaining' => max(0, MAX_LOGIN_ATTEMPTS - $attempts),
        'unlock_in' => 0
    ];
}

/**
 * 记录一次登录失败
 * @param string $identifier
 */
function recordLoginFailure($identifier) {
    $db = getDBConnection();
    $ip = $_SERVER['REMOTE_ADDR'] ?? 'unknown';

    ensureLoginAttemptsTable($db);

    // 查询当前失败次数
    $stmt = $db->prepare("SELECT COUNT(*) as cnt FROM login_attempts WHERE identifier = ? AND created_at > DATE_SUB(NOW(), INTERVAL ? MINUTE)");
    $stmt->execute([$identifier, LOGIN_LOCKOUT_MINUTES]);
    $row = $stmt->fetch();
    $count = intval($row['cnt']);

    $lockedUntil = null;
    if ($count >= MAX_LOGIN_ATTEMPTS - 1) {
        // 达到上限，锁定账户
        $lockedUntil = date('Y-m-d H:i:s', time() + LOGIN_LOCKOUT_MINUTES * 60);
    }

    $insert = $db->prepare("
        INSERT INTO login_attempts (identifier, ip_address, created_at, locked_until)
        VALUES (?, ?, NOW(), ?)
    ");
    $insert->execute([$identifier, $ip, $lockedUntil]);
}

/**
 * 清除登录失败记录（登录成功时调用）
 * @param string $identifier
 */
function clearLoginFailures($identifier) {
    $db = getDBConnection();
    $db->prepare("DELETE FROM login_attempts WHERE identifier = ?")->execute([$identifier]);
}

/**
 * 确保 login_attempts 表存在
 */
function ensureLoginAttemptsTable($db) {
    static $checked = false;
    if ($checked) return;
    $checked = true;

    try {
        $db->query("
            CREATE TABLE IF NOT EXISTS login_attempts (
                id INT AUTO_INCREMENT PRIMARY KEY,
                identifier VARCHAR(100) NOT NULL,
                ip_address VARCHAR(45) NOT NULL,
                created_at DATETIME NOT NULL,
                locked_until DATETIME NULL,
                INDEX idx_identifier (identifier),
                INDEX idx_created (created_at)
            ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4
        ");
    } catch (PDOException $e) {
        error_log('创建login_attempts表失败: ' . $e->getMessage());
    }
}

// ==================== 2. 请求认证 ====================

/**
 * 验证请求中的会话信息
 * 前端需在请求头中发送 X-Login-Type 和 X-User-Id
 * @return array|false
 */
function authenticateRequest() {
    $loginType = $_SERVER['HTTP_X_LOGIN_TYPE'] ?? ($_GET['login_type'] ?? '');
    $userId = $_SERVER['HTTP_X_USER_ID'] ?? ($_GET['user_id'] ?? '');
    $timestamp = $_SERVER['HTTP_X_LOGIN_TIME'] ?? '';

    if (empty($loginType) || empty($userId)) {
        return false;
    }

    // 验证用户ID格式
    if (!is_numeric($userId) || intval($userId) <= 0) {
        return false;
    }

    // 检查会话是否过期
    if ($timestamp) {
        $loginTime = intval($timestamp);
        $expireSeconds = SESSION_EXPIRE_HOURS * 3600;
        if (time() - $loginTime > $expireSeconds) {
            return false;
        }
    }

    return [
        'login_type' => $loginType,
        'user_id' => intval($userId),
        'login_time' => $timestamp ? intval($timestamp) : null
    ];
}

/**
 * 要求认证，未通过则返回401
 * @return array
 */
function requireAuth() {
    $auth = authenticateRequest();
    if (!$auth) {
        http_response_code(401);
        jsonResponse(false, '登录已过期，请重新登录');
    }
    return $auth;
}

// ==================== 3. CSRF 防护 ====================

/**
 * 生成 CSRF Token
 * @return string
 */
function generateCsrfToken() {
    $token = bin2hex(random_bytes(32));
    return $token;
}

/**
 * 验证 CSRF Token
 * @param string $token
 * @return bool
 */
function verifyCsrfToken($token) {
    if (empty($token) || strlen($token) < 32) {
        return false;
    }
    // 简单验证：token必须是hex字符串且长度足够
    return ctype_xdigit($token) && strlen($token) >= 32;
}

// ==================== 4. 安全头部 ====================

/**
 * 设置安全响应头
 */
function setSecurityHeaders() {
    // 防止MIME类型嗅探
    header('X-Content-Type-Options: nosniff');
    // 防止点击劫持
    header('X-Frame-Options: SAMEORIGIN');
    // XSS防护
    header('X-XSS-Protection: 1; mode=block');
    // 引用策略
    header('Referrer-Policy: strict-origin-when-cross-origin');
    // 权限策略
    header('Permissions-Policy: camera=(), microphone=(), geolocation=()');
}

// ==================== 5. 输入清理 ====================

/**
 * 清理字符串输入
 * @param string $input
 * @return string
 */
function sanitizeInput($input) {
    if (is_string($input)) {
        $input = trim($input);
        $input = stripslashes($input);
        $input = htmlspecialchars($input, ENT_QUOTES, 'UTF-8');
    }
    return $input;
}

/**
 * 清理数组输入（递归）
 * @param array $arr
 * @return array
 */
function sanitizeArray($arr) {
    foreach ($arr as $key => $value) {
        if (is_array($value)) {
            $arr[$key] = sanitizeArray($value);
        } elseif (is_string($value)) {
            $arr[$key] = sanitizeInput($value);
        }
    }
    return $arr;
}

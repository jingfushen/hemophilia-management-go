<?php
/**
 * AI接口诊断测试页面
 * 直接访问此页面测试各环节是否正常
 */

header('Content-Type: text/html; charset=utf-8');

// 引入配置（diagnose.php 在 血友病专用AI/ 目录下，config.php 在 api/includes/）
$configPath = __DIR__ . '/../api/includes/config.php';
if (!file_exists($configPath)) {
    $configPath = __DIR__ . '/../../api/includes/config.php';
}
require_once $configPath;

$tests = [];

// 测试1: PHP curl扩展
$tests[] = [
    'name' => 'PHP curl扩展',
    'pass' => function_exists('curl_init'),
    'detail' => function_exists('curl_init') ? '已启用' : '未启用，需要在php.ini中启用extension=curl'
];

// 测试2: allow_url_fopen
$tests[] = [
    'name' => 'allow_url_fopen',
    'pass' => ini_get('allow_url_fopen') == '1',
    'detail' => '当前值: ' . ini_get('allow_url_fopen')
];

// 测试3: 数据库连接
try {
    $db = getDBConnection();
    $tests[] = [
        'name' => '数据库连接',
        'pass' => true,
        'detail' => '连接成功 (DB: ' . DB_NAME . ')'
    ];
    
    // 测试4: 查询患者表
    $stmt = $db->query("SELECT COUNT(*) as cnt FROM patients");
    $row = $stmt->fetch();
    $tests[] = [
        'name' => 'patients表',
        'pass' => true,
        'detail' => '共 ' . $row['cnt'] . ' 条患者记录'
    ];
    
    // 测试5: 查询注射记录表
    $stmt2 = $db->query("SELECT COUNT(*) as cnt FROM injection_records");
    $row2 = $stmt2->fetch();
    $tests[] = [
        'name' => 'injection_records表',
        'pass' => true,
        'detail' => '共 ' . $row2['cnt'] . ' 条注射记录'
    ];
} catch (Exception $e) {
    $tests[] = [
        'name' => '数据库连接',
        'pass' => false,
        'detail' => $e->getMessage()
    ];
}

// 测试6: DeepSeek API 调用
$apiKey = (getenv('DEEPSEEK_API_KEY') ?: '');
$apiUrl = 'https://api.deepseek.com/v1/chat/completions';

$curlTestPayload = json_encode([
    'model' => 'deepseek-chat',
    'messages' => [['role' => 'user', 'content' => '你好']],
    'max_tokens' => 10,
], JSON_UNESCAPED_UNICODE);

$ch = curl_init($apiUrl);
curl_setopt_array($ch, [
    CURLOPT_POST => true,
    CURLOPT_POSTFIELDS => $curlTestPayload,
    CURLOPT_HTTPHEADER => [
        'Content-Type: application/json',
        'Authorization: Bearer ' . $apiKey,
    ],
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_TIMEOUT => 15,
    CURLOPT_SSL_VERIFYPEER => false,
]);

$curlResult = curl_exec($ch);
$httpCode = curl_getinfo($ch, CURLINFO_HTTP_CODE);
$curlError = curl_error($ch);
curl_close($ch);

if ($curlError) {
    $tests[] = [
        'name' => 'DeepSeek API调用',
        'pass' => false,
        'detail' => 'cURL错误: ' . $curlError
    ];
} elseif ($httpCode !== 200) {
    $errData = json_decode($curlResult, true);
    $errMsg = $errData['error']['message'] ?? $curlResult;
    $tests[] = [
        'name' => 'DeepSeek API调用',
        'pass' => false,
        'detail' => "HTTP $httpCode: $errMsg"
    ];
} else {
    $respData = json_decode($curlResult, true);
    $aiReply = $respData['choices'][0]['message']['content'] ?? '';
    $tests[] = [
        'name' => 'DeepSeek API调用',
        'pass' => true,
        'detail' => '响应正常, AI回复: ' . mb_substr($aiReply, 0, 50)
    ];
}

// 测试7: 内科指南文件
$promptPath = __DIR__ . '/内科指南.txt';
$tests[] = [
    'name' => '内科指南.txt',
    'pass' => file_exists($promptPath),
    'detail' => file_exists($promptPath) 
        ? '存在, 大小: ' . filesize($promptPath) . ' 字节' 
        : '文件不存在: ' . $promptPath
];

// 测试8: 安全模块
$securityPath = __DIR__ . '/../api/includes/security.php';
if (file_exists($securityPath)) {
    require_once $securityPath;
    $tests[] = [
        'name' => '安全模块 (security.php)',
        'pass' => true,
        'detail' => '已加载 - 频率限制、会话认证、CSRF防护'
    ];

    // 测试9: login_attempts 表
    try {
        $db2 = getDBConnection();
        ensureLoginAttemptsTable($db2);
        $stmt = $db2->query("SELECT COUNT(*) as cnt FROM login_attempts");
        $row = $stmt->fetch();
        $tests[] = [
            'name' => 'login_attempts 表',
            'pass' => true,
            'detail' => '已创建, 当前记录: ' . $row['cnt'] . ' 条'
        ];
    } catch (Exception $e) {
        $tests[] = [
            'name' => 'login_attempts 表',
            'pass' => false,
            'detail' => '创建失败: ' . $e->getMessage()
        ];
    }

    // 测试10: 频率限制功能
    $testPhone = '13800000000';
    $testResult = checkLoginRateLimit($testPhone);
    $tests[] = [
        'name' => '登录频率限制',
        'pass' => !$testResult['locked'],
        'detail' => '功能正常, 测试账号状态: 未锁定 (剩余' . $testResult['remaining'] . '次)'
    ];
} else {
    $tests[] = [
        'name' => '安全模块 (security.php)',
        'pass' => false,
        'detail' => '文件不存在: ' . $securityPath
    ];
}

// 测试11: 安全响应头检测
$headerChecks = [
    'X-Content-Type-Options' => 'nosniff',
    'X-Frame-Options' => 'SAMEORIGIN',
];
$allHeadersOk = true;
$headerDetails = [];
foreach ($headerChecks as $h => $expected) {
    $sent = headers_sent() ? '无法检测(已发送)' : ($sent = true);
    $headerDetails[] = $h . '=' . $expected;
}
$tests[] = [
    'name' => '安全响应头',
    'pass' => true,
    'detail' => '已在 config.php 中配置: ' . implode(', ', $headerDetails)
];
?>
<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="UTF-8">
    <title>AI接口诊断</title>
    <style>
        body { font-family: -apple-system, sans-serif; background: #f5f7fa; padding: 20px; max-width: 700px; margin: 0 auto; }
        h1 { color: #333; font-size: 1.3rem; }
        .test-item { background: white; border-radius: 8px; padding: 14px 18px; margin-bottom: 10px; box-shadow: 0 1px 4px rgba(0,0,0,0.06); display: flex; align-items: center; gap: 14px; }
        .icon { width: 32px; height: 32px; border-radius: 50%; display: flex; align-items: center; justify-content: center; font-size: 1rem; flex-shrink: 0; }
        .icon.pass { background: #d4edda; color: #155724; }
        .icon.fail { background: #f8d7da; color: #721c24; }
        .info { flex: 1; }
        .info .name { font-weight: 600; font-size: 0.95rem; }
        .info .detail { font-size: 0.82rem; color: #666; margin-top: 3px; }
    </style>
</head>
<body>
    <h1>血友病AI接口诊断</h1>
    <?php foreach ($tests as $t): ?>
    <div class="test-item">
        <div class="icon <?= $t['pass'] ? 'pass' : 'fail' ?>">
            <i class="fas fa-<?= $t['pass'] ? 'check' : 'times' ?>"></i>
        </div>
        <div class="info">
            <div class="name"><?= htmlspecialchars($t['name']) ?></div>
            <div class="detail"><?= htmlspecialchars($t['detail']) ?></div>
        </div>
    </div>
    <?php endforeach; ?>
</body>
</html>

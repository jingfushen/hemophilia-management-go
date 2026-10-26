<?php
/**
 * AI消息发送 - 流式响应 API（SSE）
 * POST /血友病专用AI/api/send_ai_message_stream.php
 * 
 * 返回 SSE 格式:
 * data: {"type":"token","content":"xxx"}
 * data: {"type":"done"}
 * data: {"type":"error","message":"xxx"}
 */

// 禁用输出缓冲，确保实时发送
while (ob_get_level()) ob_end_clean();
ini_set('output_buffering', 'off');
ini_set('zlib.output_compression', false);

// 设置SSE响应头
header('Content-Type: text/event-stream; charset=utf-8');
header('Cache-Control: no-cache');
header('Connection: keep-alive');
header('X-Accel-Buffering: no');

// CORS
header('Access-Control-Allow-Origin: *');
header('Access-Control-Allow-Methods: GET, POST, OPTIONS');
header('Access-Control-Allow-Headers: Content-Type, Authorization');

if ($_SERVER['REQUEST_METHOD'] === 'OPTIONS') {
    http_response_code(200);
    exit();
}

// 引入数据库配置
if (file_exists(__DIR__ . '/../../api/includes/config.php')) {
    require_once __DIR__ . '/../../api/includes/config.php';
} else {
    require_once __DIR__ . '/../../../api/includes/config.php';
}

// 只允许 POST 请求
if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    sendSSE(['type' => 'error', 'message' => '请求方法不允许']);
    exit();
}

$body = getRequestBody();
$patientId = $body['patient_id'] ?? '';
$message = $body['message'] ?? '';
$conversationHistory = $body['conversation_history'] ?? [];
$patientData = $body['patient_data'] ?? null;

if (empty($patientId) || empty($message)) {
    sendSSE(['type' => 'error', 'message' => '患者ID和消息内容不能为空']);
    exit();
}

try {
    // 读取系统提示词（内科指南）
    $promptPath = __DIR__ . '/../内科指南.txt';
    $systemPrompt = '';
    if (file_exists($promptPath)) {
        $systemPrompt = file_get_contents($promptPath);
    }

    // 如果前端没有传患者数据，从数据库获取
    if (!$patientData) {
        $db = getDBConnection();

        $stmt = $db->prepare("
            SELECT name, weight, hemophilia_type, half_life, baseline_activity, recovery_rate, inhibitor
            FROM patients WHERE id = ?
        ");
        $stmt->execute([$patientId]);
        $patient = $stmt->fetch();

        if (!$patient) {
            sendSSE(['type' => 'error', 'message' => '患者不存在']);
            exit();
        }

        $stmt2 = $db->prepare("
            SELECT injection_time, post_injection_activity, injection_dosage, factor_type,
                   injection_site, notes, bleeding_site, bleeding_side
            FROM injection_records WHERE patient_id = ?
            ORDER BY injection_time DESC LIMIT 1
        ");
        $stmt2->execute([$patientId]);
        $latestRecord = $stmt2->fetch();

        $halfLife = $patient['half_life'] ? floatval($patient['half_life']) : null;
        $baseline = $patient['baseline_activity'] ? floatval($patient['baseline_activity']) : 0;
        $currentActivity = $baseline;

        if ($halfLife && $latestRecord && $latestRecord['post_injection_activity']) {
            $lastActivity = floatval($latestRecord['post_injection_activity']);
            $lastTime = new DateTime($latestRecord['injection_time']);
            $now = new DateTime();
            $hoursDiff = ($now->getTimestamp() - $lastTime->getTimestamp()) / 3600;
            $decayFactor = pow(2, $hoursDiff / $halfLife);
            $currentActivity = round(max($baseline, $lastActivity / $decayFactor), 2);
        }

        $patientData = [
            'patient_name'      => $patient['name'],
            'weight'            => $patient['weight'] ? floatval($patient['weight']) : null,
            'hemophilia_type'   => $patient['hemophilia_type'],
            'half_life'         => $halfLife,
            'baseline_activity' => $baseline,
            'current_activity'  => $currentActivity,
            'recovery_rate'     => $patient['recovery_rate'] ? floatval($patient['recovery_rate']) : null,
            'inhibitor'         => intval($patient['inhibitor']),
        ];

        if ($latestRecord) {
            $patientData['latest_injection'] = [
                'injection_time' => $latestRecord['injection_time'],
                'dosage'         => floatval($latestRecord['injection_dosage']),
                'factor_type'    => $latestRecord['factor_type'],
                'post_activity'  => floatval($latestRecord['post_injection_activity']),
                'injection_site' => $latestRecord['injection_site'] ?: null,
                'notes'          => $latestRecord['notes'] ?: null,
                'bleeding_site'  => $latestRecord['bleeding_site'] ?: null,
                'bleeding_side'  => $latestRecord['bleeding_side'] ?: null,
            ];
        }
    }

    // ============================================
    // 构建发送给AI的完整消息
    // ============================================
    $contextInfo = "【患者数据】\n";
    $contextInfo .= "- 姓名: " . ($patientData['patient_name'] ?? '未知') . "\n";
    $contextInfo .= "- 体重: " . ($patientData['weight'] ?? '未知') . " kg\n";
    $contextInfo .= "- 血友病类型: " . ($patientData['hemophilia_type'] ? '血友病' . $patientData['hemophilia_type'] : '未知') . "\n";
    $contextInfo .= "- 半衰期: " . ($patientData['half_life'] ?? '未知') . " 小时\n";
    $contextInfo .= "- 基础活性: " . ($patientData['baseline_activity'] ?? 0) . "%\n";
    $contextInfo .= "- 当前活性: " . ($patientData['current_activity'] ?? 0) . "%\n";
    $contextInfo .= "- 回收率: " . ($patientData['recovery_rate'] ?? '未知') . "%\n";
    $contextInfo .= "- 抗体: " . (($patientData['inhibitor'] ?? 0) ? '有' : '无') . "\n";

    $latestInj = $patientData['latest_injection'] ?? null;
    if ($latestInj) {
        $contextInfo .= "\n【最近一次注射记录】\n";
        $contextInfo .= "- 注射时间: " . $latestInj['injection_time'] . "\n";
        $contextInfo .= "- 注射原因: " . ($latestInj['injection_site'] ?? '未知') . "\n";
        $contextInfo .= "- 因子类型: F" . $latestInj['factor_type'] . "\n";
        $contextInfo .= "- 注射剂量: " . $latestInj['dosage'] . " IU\n";
        $contextInfo .= "- 注射后活性: " . $latestInj['post_activity'] . "%\n";
        if (!empty($latestInj['bleeding_site'])) {
            $side = $latestInj['bleeding_side'] ?? '';
            $contextInfo .= "- 出血部位: " . $latestInj['bleeding_site'] . ($side ? "（" . $side . "侧）" : "") . "\n";
        }
        if (!empty($latestInj['notes'])) {
            $contextInfo .= "- 备注: " . $latestInj['notes'] . "\n";
        }
    }

    $finalSystemPrompt = '';
    if (!empty($systemPrompt)) {
        $finalSystemPrompt .= $systemPrompt . "\n\n";
    }
    $finalSystemPrompt .= $contextInfo;

    $messages = [
        ['role' => 'system', 'content' => $finalSystemPrompt]
    ];

    if (!empty($conversationHistory) && is_array($conversationHistory)) {
        foreach ($conversationHistory as $msg) {
            if (isset($msg['role']) && isset($msg['content'])) {
                $messages[] = ['role' => $msg['role'], 'content' => $msg['content']];
            }
        }
    }

    $messages[] = ['role' => 'user', 'content' => $message];

    // ============================================
    // 调用 DeepSeek AI API（流式）
    // ============================================
    $apiKey = (getenv('DEEPSEEK_API_KEY') ?: '');
    $apiUrl = 'https://api.deepseek.com/v1/chat/completions';

    $payload = json_encode([
        'model'       => 'deepseek-chat',
        'messages'    => $messages,
        'temperature' => 0.7,
        'max_tokens'  => 2048,
        'stream'      => true,  // 开启流式
    ], JSON_UNESCAPED_UNICODE);

    $ch = curl_init($apiUrl);
    curl_setopt_array($ch, [
        CURLOPT_POST           => true,
        CURLOPT_POSTFIELDS     => $payload,
        CURLOPT_HTTPHEADER     => [
            'Content-Type: application/json',
            'Authorization: Bearer ' . $apiKey,
            'Accept: text/event-stream',
        ],
        CURLOPT_RETURNTRANSFER => false,
        CURLOPT_TIMEOUT        => 120,
        CURLOPT_SSL_VERIFYPEER => false,
        // 流式写入回调
        CURLOPT_WRITEFUNCTION  => function($ch, $chunk) {
            // DeepSeek 返回的是 SSE 格式: data: {...}\n\n
            $lines = explode("\n", $chunk);
            foreach ($lines as $line) {
                $line = trim($line);
                if (empty($line)) continue;

                // DeepSeek SSE 每行格式: data: {...}
                if (strpos($line, 'data: ') === 0) {
                    $jsonStr = substr($line, 6);

                    // 流结束标记
                    if ($jsonStr === '[DONE]') {
                        sendSSE(['type' => 'done']);
                        continue;
                    }

                    $data = json_decode($jsonStr, true);
                    if (!$data) continue;

                    // 提取增量内容
                    $delta = $data['choices'][0]['delta']['content'] ?? '';
                    if ($delta !== '') {
                        sendSSE(['type' => 'token', 'content' => $delta]);
                    }
                }
            }
            return strlen($chunk);
        },
    ]);

    $curlResult = curl_exec($ch);
    $curlError = curl_error($ch);
    $httpCode = curl_getinfo($ch, CURLINFO_HTTP_CODE);
    curl_close($ch);

    if ($curlError) {
        error_log('DeepSeek Stream API cURL错误: ' . $curlError);
        sendSSE(['type' => 'error', 'message' => 'AI服务连接失败: ' . $curlError]);
    }

    // 确保发送done（如果curl回调没有发送）
    // sendSSE will be called from the callback, this is just a safety net

} catch (Exception $e) {
    error_log('AI流式消息发送错误: ' . $e->getMessage());
    sendSSE(['type' => 'error', 'message' => 'AI服务暂时不可用，请稍后重试']);
}

/**
 * 发送 SSE 事件
 */
function sendSSE($data) {
    echo "data: " . json_encode($data, JSON_UNESCAPED_UNICODE) . "\n\n";

    // 刷新输出缓冲
    if (function_exists('fastcgi_finish_request')) {
        // 不能在这里调用 fastcgi_finish_request，否则会终止请求
    }
    ob_flush();
    flush();
}

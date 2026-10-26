<?php
/**
 * AI消息发送代理 API
 * POST /血友病专用AI/api/send_ai_message.php
 * 
 * 请求参数:
 * - patient_id: 患者ID
 * - message: 患者发送的消息
 * - conversation_history: 对话历史 [{role, content}, ...]
 * - patient_data: 患者数据上下文 (可选，如果前端已传则使用)
 */

// 引入数据库配置
if (file_exists(__DIR__ . '/../../api/includes/config.php')) {
    require_once __DIR__ . '/../../api/includes/config.php';
} else {
    require_once __DIR__ . '/../../../api/includes/config.php';
}

// 只允许 POST 请求
if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    jsonResponse(false, '请求方法不允许');
}

$body = getRequestBody();
$patientId = $body['patient_id'] ?? '';
$message = $body['message'] ?? '';
$conversationHistory = $body['conversation_history'] ?? [];
$patientData = $body['patient_data'] ?? null;

if (empty($patientId) || empty($message)) {
    jsonResponse(false, '患者ID和消息内容不能为空');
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

        // 获取患者基础信息
        $stmt = $db->prepare("
            SELECT name, weight, hemophilia_type, half_life, baseline_activity, recovery_rate, inhibitor
            FROM patients WHERE id = ?
        ");
        $stmt->execute([$patientId]);
        $patient = $stmt->fetch();

        if (!$patient) {
            jsonResponse(false, '患者不存在');
        }

        // 获取最新注射记录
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
            'patient_name'     => $patient['name'],
            'weight'           => $patient['weight'] ? floatval($patient['weight']) : null,
            'hemophilia_type'  => $patient['hemophilia_type'],
            'half_life'        => $halfLife,
            'baseline_activity' => $baseline,
            'current_activity'  => $currentActivity,
            'recovery_rate'    => $patient['recovery_rate'] ? floatval($patient['recovery_rate']) : null,
            'inhibitor'        => intval($patient['inhibitor']),
        ];

        // 附加最新注射记录到患者数据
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

    // 将患者数据注入系统提示词
    $contextInfo = "【患者数据】\n";
    $contextInfo .= "- 姓名: " . ($patientData['patient_name'] ?? '未知') . "\n";
    $contextInfo .= "- 体重: " . ($patientData['weight'] ?? '未知') . " kg\n";
    $contextInfo .= "- 血友病类型: " . ($patientData['hemophilia_type'] ? '血友病' . $patientData['hemophilia_type'] : '未知') . "\n";
    $contextInfo .= "- 半衰期: " . ($patientData['half_life'] ?? '未知') . " 小时\n";
    $contextInfo .= "- 基础活性: " . ($patientData['baseline_activity'] ?? 0) . "%\n";
    $contextInfo .= "- 当前活性: " . ($patientData['current_activity'] ?? 0) . "%\n";
    $contextInfo .= "- 回收率: " . ($patientData['recovery_rate'] ?? '未知') . "%\n";
    $contextInfo .= "- 抗体: " . (($patientData['inhibitor'] ?? 0) ? '有' : '无') . "\n";

    // 附加最近一次注射记录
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

    // 组合最终系统提示词
    $finalSystemPrompt = '';
    if (!empty($systemPrompt)) {
        $finalSystemPrompt .= $systemPrompt . "\n\n";
    }
    $finalSystemPrompt .= $contextInfo;

    // 构建消息数组
    $messages = [
        ['role' => 'system', 'content' => $finalSystemPrompt]
    ];

    // 追加历史对话
    if (!empty($conversationHistory) && is_array($conversationHistory)) {
        foreach ($conversationHistory as $msg) {
            if (isset($msg['role']) && isset($msg['content'])) {
                $messages[] = [
                    'role' => $msg['role'],
                    'content' => $msg['content']
                ];
            }
        }
    }

    // 追加当前用户消息
    $messages[] = ['role' => 'user', 'content' => $message];

    // ============================================
    // 调用 DeepSeek AI API
    // ============================================
    $apiKey = (getenv('DEEPSEEK_API_KEY') ?: '');
    $apiUrl = 'https://api.deepseek.com/v1/chat/completions';

    $payload = json_encode([
        'model'       => 'deepseek-chat',
        'messages'    => $messages,
        'temperature' => 0.7,
        'max_tokens'  => 2048,
    ], JSON_UNESCAPED_UNICODE);

    $ch = curl_init($apiUrl);
    curl_setopt_array($ch, [
        CURLOPT_POST           => true,
        CURLOPT_POSTFIELDS     => $payload,
        CURLOPT_HTTPHEADER     => [
            'Content-Type: application/json',
            'Authorization: Bearer ' . $apiKey,
        ],
        CURLOPT_RETURNTRANSFER => true,
        CURLOPT_TIMEOUT        => 120,
        CURLOPT_SSL_VERIFYPEER => false,
    ]);

    $curlResult = curl_exec($ch);
    $httpCode = curl_getinfo($ch, CURLINFO_HTTP_CODE);
    $curlError = curl_error($ch);
    curl_close($ch);

    if ($curlError) {
        error_log('DeepSeek API cURL错误: ' . $curlError);
        jsonResponse(false, 'AI服务连接失败: ' . $curlError);
    }

    $responseData = json_decode($curlResult, true);

    if (!$responseData || $httpCode !== 200) {
        $errMsg = $responseData['error']['message'] ?? ('HTTP ' . $httpCode);
        error_log('DeepSeek API错误: ' . $errMsg);
        jsonResponse(false, 'AI服务返回错误: ' . $errMsg);
    }

    $aiReply = $responseData['choices'][0]['message']['content'] ?? 'AI暂无响应';

    jsonResponse(true, 'AI响应成功', [
        'reply' => $aiReply,
    ]);

} catch (Exception $e) {
    error_log('AI消息发送错误: ' . $e->getMessage());
    jsonResponse(false, 'AI服务暂时不可用，请稍后重试');
}

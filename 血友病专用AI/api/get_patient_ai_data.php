<?php
/**
 * 获取AI页面所需的患者数据
 * GET /血友病专用AI/api/get_patient_ai_data.php?patient_id=1
 * 
 * 返回: 体重、血友病类型、半衰期、当前活性(实时计算)、系统提示词
 */

// 引入数据库配置
if (file_exists(__DIR__ . '/../../api/includes/config.php')) {
    require_once __DIR__ . '/../../api/includes/config.php';
} else {
    require_once __DIR__ . '/../../../api/includes/config.php';
}

header('Content-Type: application/json; charset=utf-8');

$patientId = $_GET['patient_id'] ?? '';

if (empty($patientId) || !is_numeric($patientId)) {
    jsonResponse(false, '患者ID参数无效');
}

try {
    $db = getDBConnection();

    // 1. 查询患者基础信息
    $stmt = $db->prepare("
        SELECT id, name, weight, hemophilia_type, half_life, baseline_activity, recovery_rate, inhibitor
        FROM patients
        WHERE id = ?
    ");
    $stmt->execute([$patientId]);
    $patient = $stmt->fetch();

    if (!$patient) {
        jsonResponse(false, '患者不存在');
    }

    // 2. 获取最新一条注射记录，用于计算当前活性
    $stmt2 = $db->prepare("
        SELECT injection_time, post_injection_activity, injection_dosage, factor_type,
               injection_site, notes, bleeding_site, bleeding_side
        FROM injection_records
        WHERE patient_id = ?
        ORDER BY injection_time DESC
        LIMIT 1
    ");
    $stmt2->execute([$patientId]);
    $latestRecord = $stmt2->fetch();

    // 3. 计算当前活性
    $currentActivity = null;
    $halfLife = $patient['half_life'] ? floatval($patient['half_life']) : null;
    $baseline = $patient['baseline_activity'] ? floatval($patient['baseline_activity']) : 0;

    if ($halfLife && $latestRecord && $latestRecord['post_injection_activity']) {
        $lastActivity = floatval($latestRecord['post_injection_activity']);
        $lastInjectionTime = new DateTime($latestRecord['injection_time']);
        $now = new DateTime();
        $hoursDiff = ($now->getTimestamp() - $lastInjectionTime->getTimestamp()) / 3600;

        // 半衰期衰减公式: 当前活性 = 注射后活性 / 2^(经过小时数/半衰期)
        $decayFactor = pow(2, $hoursDiff / $halfLife);
        $calculated = $lastActivity / $decayFactor;
        $currentActivity = round(max($baseline, $calculated), 2);
    } else {
        $currentActivity = $baseline;
    }

    // 4. 读取系统提示词文件（内科指南）
    $promptPath = __DIR__ . '/../内科指南.txt';
    $systemPrompt = '';
    if (file_exists($promptPath)) {
        $systemPrompt = file_get_contents($promptPath);
    }

    // 5. 组装返回数据
    $data = [
        'patient_id'    => intval($patient['id']),
        'patient_name'  => $patient['name'],
        'weight'        => $patient['weight'] ? floatval($patient['weight']) : null,
        'hemophilia_type' => $patient['hemophilia_type'] ?: null,
        'half_life'     => $halfLife,
        'baseline_activity' => $baseline,
        'recovery_rate' => $patient['recovery_rate'] ? floatval($patient['recovery_rate']) : null,
        'inhibitor'     => intval($patient['inhibitor']),
        'current_activity'  => $currentActivity,
        'latest_injection'  => $latestRecord ? [
            'injection_time'    => $latestRecord['injection_time'],
            'dosage'            => floatval($latestRecord['injection_dosage']),
            'factor_type'       => $latestRecord['factor_type'],
            'post_activity'     => floatval($latestRecord['post_injection_activity']),
            'injection_site'    => $latestRecord['injection_site'] ?: null,
            'notes'             => $latestRecord['notes'] ?: null,
            'bleeding_site'     => $latestRecord['bleeding_site'] ?: null,
            'bleeding_side'     => $latestRecord['bleeding_side'] ?: null,
        ] : null,
        'system_prompt' => $systemPrompt,
    ];

    jsonResponse(true, '获取成功', $data);

} catch (PDOException $e) {
    error_log('获取AI患者数据错误: ' . $e->getMessage());
    jsonResponse(false, '获取数据失败，请稍后重试');
}

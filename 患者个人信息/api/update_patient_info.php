<?php
/**
 * 更新患者信息 API
 * POST /api/update_patient_info.php
 * 
 * 请求参数:
 * - patient_id: 患者ID (必需)
 * - name: 姓名 (可选)
 * - gender: 性别 (可选, male/female)
 * - age: 年龄 (可选)
 * - province: 省份 (可选)
 * - city: 城市 (可选)
 * - weight: 体重 (可选)
 * - half_life: 半衰期 (可选)
 * - recovery_rate: 回收率 (可选)
 * - baseline_activity: 基础活性 (可选)
 * - inhibitor: 抑制物 (可选, 0/1)
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "message": "更新成功",
 *   "data": { ...更新后的患者信息... }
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
$patientId = $body['patient_id'] ?? '';

// 参数验证
if (empty($patientId)) {
    jsonResponse(false, '患者ID不能为空');
}

if (!is_numeric($patientId)) {
    jsonResponse(false, '患者ID格式不正确');
}

try {
    $db = getDBConnection();
    
    // 检查患者是否存在
    $checkStmt = $db->prepare("SELECT id FROM patients WHERE id = ?");
    $checkStmt->execute([$patientId]);
    if (!$checkStmt->fetch()) {
        jsonResponse(false, '患者不存在');
    }
    
    // 构建更新字段
    $updateFields = [];
    $params = [];
    
    // 允许的更新字段
    $allowedFields = [
        'name', 'gender', 'age', 'province', 'city', 'weight',
        'half_life', 'recovery_rate', 'baseline_activity', 'inhibitor'
    ];
    
    foreach ($allowedFields as $field) {
        if (isset($body[$field])) {
            // 性别转换
            if ($field === 'gender') {
                $body[$field] = $body[$field] === '男' ? 'male' : 'female';
            }
            $updateFields[] = "$field = ?";
            $params[] = $body[$field];
        }
    }
    
    if (empty($updateFields)) {
        jsonResponse(false, '没有要更新的字段');
    }
    
    // 添加患者ID到参数
    $params[] = $patientId;
    
    // 执行更新
    $sql = "UPDATE patients SET " . implode(', ', $updateFields) . " WHERE id = ?";
    $stmt = $db->prepare($sql);
    $stmt->execute($params);
    
    // 获取更新后的患者信息
    $selectStmt = $db->prepare("
        SELECT id, phone, name, gender, age, hemophilia_type, 
               province, city, half_life, recovery_rate, inhibitor, 
               baseline_activity, weight
        FROM patients 
        WHERE id = ?
    ");
    $selectStmt->execute([$patientId]);
    $patient = $selectStmt->fetch();
    
    // 返回更新后的患者信息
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
    
    jsonResponse(true, '更新成功', $patientData);
    
} catch (PDOException $e) {
    error_log('更新患者信息错误: ' . $e->getMessage());
    jsonResponse(false, '更新失败，请稍后重试');
}

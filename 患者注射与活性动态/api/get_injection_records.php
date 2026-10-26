<?php
/**
 * 获取患者注射记录 API
 * GET /api/get_injection_records.php
 * 
 * 请求参数:
 * - patient_id: 患者ID（必填）
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "data": [
 *     {
 *       "id": 1,
 *       "injection_time": "2026-01-25 08:30:00",
 *       "injection_dosage": 2000,
 *       "factor_type": "VIII",
 *       "post_injection_activity": 85.50,
 *       "injection_site": "规律性替代治疗",
 *       "notes": "预防性治疗"
 *     }
 *   ]
 * }
 */

// 动态确定 config.php 路径
if (file_exists(__DIR__ . '/../../api/includes/config.php')) {
    require_once __DIR__ . '/../../api/includes/config.php';
    require_once __DIR__ . '/../../api/includes/cache-wrapper.php';
} else {
    require_once __DIR__ . '/../../../api/includes/config.php';
    require_once __DIR__ . '/../../../api/includes/cache-wrapper.php';
}

// 只允许 GET 请求
if ($_SERVER['REQUEST_METHOD'] !== 'GET') {
    jsonResponse(false, '请求方法不允许');
}

// 获取患者ID
$patient_id = isset($_GET['patient_id']) ? intval($_GET['patient_id']) : 0;

if ($patient_id <= 0) {
    jsonResponse(false, '患者ID不能为空');
}

// 生成缓存键
$cacheKey = generateApiCacheKey('injection_records_' . $patient_id);

try {
    // 使用缓存包装器获取数据
    $records = CacheWrapper::wrap(function() use ($patient_id) {
        $db = getDBConnection();
        
        // 查询该患者的所有注射记录（只获取必要字段）
        $sql = "
            SELECT 
                id,
                patient_id,
                injection_time,
                injection_dosage,
                factor_type,
                post_injection_activity,
                injection_site,
                bleeding_site,
                bleeding_side,
                notes,
                created_at
            FROM injection_records
            WHERE patient_id = ?
            ORDER BY injection_time ASC
        ";
        
        $stmt = $db->prepare($sql);
        $stmt->execute([$patient_id]);
        return $stmt->fetchAll();
    }, $cacheKey, 180); // 缓存3分钟
    
    jsonResponse(true, '获取成功', $records);
    
} catch (PDOException $e) {
    error_log('获取注射记录错误: ' . $e->getMessage());
    jsonResponse(false, '获取失败，请稍后重试');
}

<?php
/**
 * 删除DICOM影像 API
 * POST /api/delete_dicom.php
 * 
 * 请求参数:
 * - patient_id: 患者ID（必填）
 * - dicom_batch_id: DICOM批次ID（必填）
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "message": "删除成功"
 * }
 */

header('Access-Control-Allow-Origin: *');
header('Access-Control-Allow-Methods: POST, OPTIONS');
header('Access-Control-Allow-Headers: Content-Type');
header('Content-Type: application/json; charset=utf-8');

if ($_SERVER['REQUEST_METHOD'] === 'OPTIONS') {
    http_response_code(200);
    exit();
}

if (file_exists(__DIR__ . '/../../api/includes/config.php')) {
    require_once __DIR__ . '/../../api/includes/config.php';
} else {
    require_once __DIR__ . '/../../../api/includes/config.php';
}

if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    jsonResponse(false, '请求方法不允许');
}

// 调试日志
error_log('delete_dicom.php - 接收到的参数: ' . json_encode(getRequestBody()));

$body = getRequestBody();

$patient_id = isset($body['patient_id']) ? intval($body['patient_id']) : 0;
$dicom_batch_id = isset($body['dicom_batch_id']) ? trim($body['dicom_batch_id']) : '';

if ($patient_id <= 0) {
    jsonResponse(false, '患者ID不能为空');
}

if (empty($dicom_batch_id)) {
    jsonResponse(false, 'DICOM批次ID不能为空');
}

try {
    $db = getDBConnection();
    
    // 查询该批次的影像记录
    error_log('delete_dicom.php - 查询批次ID: ' . $dicom_batch_id);
    $stmt = $db->prepare("SELECT upload_batch_id, folder_name FROM patient_dicom_images WHERE patient_id = ? AND upload_batch_id = ? LIMIT 1");
    $stmt->execute([$patient_id, $dicom_batch_id]);
    $record = $stmt->fetch();
    
    if (!$record) {
        error_log('delete_dicom.php - 错误: 影像记录不存在');
        jsonResponse(false, '影像记录不存在');
    }
    
    // 获取上传目录路径
    $base_upload_dir = __DIR__ . '/../../uploads/dicom';
    $patient_dir = $base_upload_dir . '/patient_' . $patient_id;
    $upload_dir = $patient_dir . '/' . $dicom_batch_id;
    
    error_log('delete_dicom.php - 尝试删除目录: ' . $upload_dir);
    
    // 删除数据库记录
    $stmt = $db->prepare("DELETE FROM patient_dicom_images WHERE patient_id = ? AND upload_batch_id = ?");
    $stmt->execute([$patient_id, $dicom_batch_id]);
    
    // 删除物理文件
    if (file_exists($upload_dir)) {
        deleteDirectory($upload_dir);
        error_log('delete_dicom.php - 目录删除成功: ' . $upload_dir);
    } else {
        error_log('delete_dicom.php - 目录不存在: ' . $upload_dir);
    }
    
    jsonResponse(true, '删除成功');
    
} catch (PDOException $e) {
    error_log('删除DICOM影像错误: ' . $e->getMessage());
    jsonResponse(false, '删除失败，请稍后重试');
}

function deleteDirectory($dir) {
    if (!file_exists($dir)) {
        return;
    }
    
    $files = array_diff(scandir($dir), ['.', '..']);
    foreach ($files as $file) {
        $path = $dir . '/' . $file;
        if (is_dir($path)) {
            deleteDirectory($path);
        } else {
            unlink($path);
        }
    }
    rmdir($dir);
}

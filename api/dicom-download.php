<?php
/**
 * DICOM 文件下载 API
 * 支持分块传输和断点续传
 */

require_once 'includes/config.php';

// 获取参数
$fileId = isset($_GET['id']) ? intval($_GET['id']) : 0;
$batchId = isset($_GET['batch']) ? trim($_GET['batch']) : '';

if ($fileId <= 0) {
    http_response_code(400);
    exit(json_encode(['success' => false, 'message' => 'Invalid file ID']));
}

try {
    $db = getDBConnection();
    
    // 查询文件信息
    $stmt = $db->prepare("
        SELECT file_path, file_name, file_size, file_type 
        FROM patient_dicom_images 
        WHERE id = ? AND upload_batch_id = ? AND status = 'active'
    ");
    $stmt->execute([$fileId, $batchId]);
    $file = $stmt->fetch(PDO::FETCH_ASSOC);
    
    if (!$file) {
        http_response_code(404);
        exit(json_encode(['success' => false, 'message' => 'File not found']));
    }
    
    $filePath = __DIR__ . '/../' . $file['file_path'];
    
    if (!file_exists($filePath)) {
        http_response_code(404);
        exit(json_encode(['success' => false, 'message' => 'File not found on server']));
    }
    
    $fileSize = filesize($filePath);
    $fileName = $file['file_name'];
    
    // 设置响应头
    header('Content-Type: application/dicom');
    header('Content-Disposition: attachment; filename="' . rawurlencode($fileName) . '"');
    header('Content-Length: ' . $fileSize);
    header('Accept-Ranges: bytes');
    header('Cache-Control: public, max-age=3600');
    
    // 支持断点续传
    $range = isset($_SERVER['HTTP_RANGE']) ? $_SERVER['HTTP_RANGE'] : null;
    
    if ($range) {
        // 解析Range头
        preg_match('/bytes=(\d+)-(\d+)?/', $range, $matches);
        $start = intval($matches[1]);
        $end = isset($matches[2]) ? intval($matches[2]) : $fileSize - 1;
        $length = $end - $start + 1;
        
        // 设置206 Partial Content状态码
        http_response_code(206);
        header('Content-Length: ' . $length);
        header("Content-Range: bytes $start-$end/$fileSize");
        
        // 读取并输出文件的指定范围
        $fp = fopen($filePath, 'rb');
        fseek($fp, $start);
        
        $bytesRead = 0;
        while ($bytesRead < $length && !feof($fp)) {
            $chunkSize = min(8192, $length - $bytesRead); // 8KB chunks
            $data = fread($fp, $chunkSize);
            echo $data;
            flush();
            $bytesRead += strlen($data);
        }
        
        fclose($fp);
    } else {
        // 正常下载
        readfile($filePath);
    }
    
    // 记录下载日志（可选）
    // error_log("DICOM下载: fileId={$fileId}, size={$fileSize}");
    
} catch (PDOException $e) {
    error_log('DICOM下载错误: ' . $e->getMessage());
    http_response_code(500);
    exit(json_encode(['success' => false, 'message' => 'Server error']));
}

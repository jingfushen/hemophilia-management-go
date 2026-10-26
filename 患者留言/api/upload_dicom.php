<?php
/**
 * DICOM影像上传API
 * POST /api/upload_dicom.php
 * 
 * 支持上传单个DICOM文件或整个文件夹
 * 
 * 请求方式: multipart/form-data
 * 请求参数:
 * - patient_id: 患者ID（必填）
 * - files[]: 上传的文件数组
 * - folder_name: 文件夹名称（可选）
 * - notes: 备注说明（可选）
 * - relative_paths[]: 文件在原始文件夹中的相对路径数组（用于保持目录结构）
 * - batch_id: 批次ID（可选，用于队列上传多个文件到同一批次）
 * 
 * 成功响应:
 * {
 *   "success": true,
 *   "message": "上传成功",
 *   "data": {
 *     "batch_id": "xxx",
 *     "uploaded_count": 10,
 *     "total_size": 12345678
 *   }
 * }
 */

// 启用错误报告
error_reporting(E_ALL);
ini_set('display_errors', 1);

// 设置CORS头
header('Access-Control-Allow-Origin: *');
header('Access-Control-Allow-Methods: POST, OPTIONS');
header('Access-Control-Allow-Headers: Content-Type');
header('Content-Type: application/json; charset=utf-8');

// 处理OPTIONS预检请求
if ($_SERVER['REQUEST_METHOD'] === 'OPTIONS') {
    http_response_code(200);
    exit();
}

// 动态确定 config.php 路径
if (file_exists(__DIR__ . '/../../api/includes/config.php')) {
    require_once __DIR__ . '/../../api/includes/config.php';
} else {
    require_once __DIR__ . '/../../../api/includes/config.php';
}

// 设置更大的内存限制和执行时间（DICOM文件通常较大）
ini_set('memory_limit', '1024M');
ini_set('max_execution_time', 600);

// 动态设置上传大小限制（覆盖php.ini）
ini_set('upload_max_filesize', '1024M');
ini_set('post_max_size', '1024M');
ini_set('max_input_time', 300);

// 输出上传配置信息（用于调试）
error_log('upload_dicom.php - PHP配置: upload_max_filesize=' . ini_get('upload_max_filesize') . ', post_max_size=' . ini_get('post_max_size') . ', max_execution_time=' . ini_get('max_execution_time'));

// 只允许 POST 请求
if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    jsonResponse(false, '请求方法不允许');
}

// 获取患者ID
$patient_id = isset($_POST['patient_id']) ? intval($_POST['patient_id']) : 0;
if ($patient_id <= 0) {
    jsonResponse(false, '患者ID不能为空');
}

// 检查是否有文件上传
if (empty($_FILES['files'])) {
    error_log('upload_dicom.php - 错误: 没有文件上传');
    error_log('upload_dicom.php - $_FILES内容: ' . json_encode($_FILES));
    jsonResponse(false, '请选择要上传的文件');
}

// 检查上传错误
if (isset($_FILES['files']) && is_array($_FILES['files']['error'])) {
    foreach ($_FILES['files']['error'] as $index => $error) {
        if ($error !== UPLOAD_ERR_OK) {
            error_log('upload_dicom.php - 文件 ' . $index . ' 上传错误码: ' . $error);
        }
    }
}

// 获取其他参数
$folder_name = isset($_POST['folder_name']) ? trim($_POST['folder_name']) : null;
$notes = isset($_POST['notes']) ? trim($_POST['notes']) : null;
$relative_paths = isset($_POST['relative_paths']) ? $_POST['relative_paths'] : [];

// 获取或生成批次ID（支持队列上传到同一批次）
$batch_id = isset($_POST['batch_id']) ? trim($_POST['batch_id']) : null;
if (empty($batch_id)) {
    // 生成更短的批次ID以避免路径过长
    $batch_id = date('ymd_His') . '_' . substr(bin2hex(random_bytes(4)), 0, 8);
}

// 调试日志
error_log('upload_dicom.php - patient_id: ' . $patient_id);
error_log('upload_dicom.php - batch_id: ' . $batch_id);
error_log('upload_dicom.php - folder_name: ' . $folder_name);
error_log('upload_dicom.php - notes: ' . $notes);
error_log('upload_dicom.php - files: ' . json_encode($_FILES['files']));
error_log('upload_dicom.php - relative_paths: ' . json_encode($relative_paths));

// 定义上传目录
$base_upload_dir = __DIR__ . '/../../uploads/dicom';
$patient_dir = $base_upload_dir . '/patient_' . $patient_id;
$batch_dir = $patient_dir . '/' . $batch_id;

// 创建目录
error_log('upload_dicom.php - 尝试创建目录: ' . $batch_dir);
if (!file_exists($batch_dir)) {
    if (!mkdir($batch_dir, 0755, true)) {
        error_log('upload_dicom.php - 错误: 创建上传目录失败: ' . $batch_dir);
        jsonResponse(false, '创建上传目录失败，请检查目录权限');
    }
    error_log('upload_dicom.php - 目录创建成功: ' . $batch_dir);
} else {
    error_log('upload_dicom.php - 目录已存在: ' . $batch_dir);
}

// 允许的文件扩展名（包括DICOM和常见医学图像格式）
$allowed_extensions = ['dcm', 'dicom', 'dic', 'jpg', 'jpeg', 'png', 'bmp', 'tiff', 'tif', 'nii', 'nii.gz'];
// DICOM文件可能没有扩展名，所以也检查MIME类型
$allowed_mime_types = [
    'application/dicom',
    'application/octet-stream', // DICOM文件常见MIME
    'image/jpeg',
    'image/png',
    'image/bmp',
    'image/tiff'
];

// 处理上传的文件
$files = $_FILES['files'];
$uploaded_count = 0;
$total_size = 0;
$uploaded_files = [];
$errors = [];

try {
    $db = getDBConnection();
    $db->beginTransaction();
    
    // 检查表是否存在，不存在则创建
    $db->exec("
        CREATE TABLE IF NOT EXISTS `patient_dicom_images` (
          `id` int(11) NOT NULL AUTO_INCREMENT COMMENT '记录ID',
          `patient_id` int(11) NOT NULL COMMENT '患者ID',
          `study_instance_uid` varchar(128) DEFAULT NULL COMMENT 'DICOM Study Instance UID',
          `series_instance_uid` varchar(128) DEFAULT NULL COMMENT 'DICOM Series Instance UID',
          `sop_instance_uid` varchar(128) DEFAULT NULL COMMENT 'DICOM SOP Instance UID',
          `folder_name` varchar(255) DEFAULT NULL COMMENT '文件夹名称',
          `file_name` varchar(255) NOT NULL COMMENT '原始文件名',
          `file_path` varchar(500) NOT NULL COMMENT '服务器存储路径',
          `file_size` bigint(20) DEFAULT 0 COMMENT '文件大小（字节）',
          `file_type` varchar(50) DEFAULT 'dicom' COMMENT '文件类型',
          `modality` varchar(16) DEFAULT NULL COMMENT '影像模式',
          `patient_name_dicom` varchar(100) DEFAULT NULL COMMENT 'DICOM中的患者姓名',
          `study_date` date DEFAULT NULL COMMENT '检查日期',
          `study_description` varchar(255) DEFAULT NULL COMMENT '检查描述',
          `series_description` varchar(255) DEFAULT NULL COMMENT '序列描述',
          `institution_name` varchar(100) DEFAULT NULL COMMENT '医疗机构名称',
          `upload_batch_id` varchar(64) NOT NULL COMMENT '上传批次ID',
          `status` enum('active','deleted') DEFAULT 'active' COMMENT '文件状态',
          `notes` text DEFAULT NULL COMMENT '备注说明',
          `created_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP COMMENT '上传时间',
          `updated_at` timestamp NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
          PRIMARY KEY (`id`),
          KEY `idx_patient_id` (`patient_id`),
          KEY `idx_study_instance_uid` (`study_instance_uid`),
          KEY `idx_upload_batch_id` (`upload_batch_id`),
          KEY `idx_created_at` (`created_at`)
        ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='患者DICOM影像存储表'
    ");
    
    // 处理每个文件
    $file_count = is_array($files['name']) ? count($files['name']) : 1;
    
    error_log('upload_dicom.php - 开始处理文件，数量: ' . $file_count);
    
    for ($i = 0; $i < $file_count; $i++) {
        // 获取文件信息
        $file_name = is_array($files['name']) ? $files['name'][$i] : $files['name'];
        $file_tmp = is_array($files['tmp_name']) ? $files['tmp_name'][$i] : $files['tmp_name'];
        $file_size = is_array($files['size']) ? $files['size'][$i] : $files['size'];
        $file_error = is_array($files['error']) ? $files['error'][$i] : $files['error'];
        $file_type = is_array($files['type']) ? $files['type'][$i] : $files['type'];
        
        error_log('upload_dicom.php - 处理文件 ' . $i . ': ' . $file_name . ', size: ' . $file_size . ', error: ' . $file_error);
        
        // 检查上传错误
        if ($file_error !== UPLOAD_ERR_OK) {
            $errors[] = "文件 {$file_name} 上传失败，错误码: {$file_error}";
            error_log('upload_dicom.php - 错误: 文件 ' . $file_name . ' 上传失败，错误码: ' . $file_error);
            continue;
        }
        
        // 检查文件是否为空
        if ($file_size === 0) {
            $errors[] = "文件 {$file_name} 是空文件";
            error_log('upload_dicom.php - 错误: 文件 ' . $file_name . ' 是空文件');
            continue;
        }
        
        // 获取文件扩展名
        $ext = strtolower(pathinfo($file_name, PATHINFO_EXTENSION));
        
        // ========== ZIP文件：直接存储，不解压 ==========
        if ($ext === 'zip') {
            $save_filename = date('His') . '_' . $i . '.zip';
            $save_path = $batch_dir . '/' . $save_filename;
            
            if (!move_uploaded_file($file_tmp, $save_path)) {
                $errors[] = "ZIP文件 {$file_name} 保存失败";
                continue;
            }
            
            $relative_file_path = str_replace(__DIR__ . '/../../', '', $save_path);
            
            $stmt = $db->prepare("
                INSERT INTO patient_dicom_images 
                (patient_id, folder_name, file_name, file_path, file_size, file_type, upload_batch_id, notes)
                VALUES (?, ?, ?, ?, ?, 'zip', ?, ?)
            ");
            $stmt->execute([
                $patient_id,
                pathinfo($file_name, PATHINFO_FILENAME),
                $file_name,
                $relative_file_path,
                $file_size,
                $batch_id,
                $notes
            ]);
            
            $uploaded_count++;
            $total_size += $file_size;
            $uploaded_files[] = ['name' => $file_name, 'size' => $file_size, 'type' => 'zip'];
            error_log("upload_dicom.php - ZIP文件保存成功: {$save_path}");
            continue;
        }
        
        // ========== 非ZIP文件：原有DICOM/图片处理逻辑 ==========
        
        // 检测是否为DICOM文件（检查文件头）
        $is_dicom = false;
        if ($fp = fopen($file_tmp, 'rb')) {
            fseek($fp, 128);
            $dicm = fread($fp, 4);
            if ($dicm === 'DICM') {
                $is_dicom = true;
            }
            fclose($fp);
        }
        
        // 确定文件类型
        $detected_type = $is_dicom ? 'dicom' : ($ext ?: 'unknown');
        
        // 获取相对路径（如果有）
        $relative_path = isset($relative_paths[$i]) ? $relative_paths[$i] : '';
        
        // 生成更短的存储路径以避免路径过长
        $save_filename = date('His') . '_' . $i . '.dcm';
        
        // 使用简短的目录名，避免使用长UID
        if ($relative_path) {
            $sub_dir = dirname($relative_path);
            if ($sub_dir && $sub_dir !== '.') {
                // 使用简短的目录名，如 series_1, series_2 等
                $sub_dir_parts = explode('/', $sub_dir);
                $series_name = 'series_' . (count($uploaded_files) + 1);
                $target_dir = $batch_dir . '/' . $series_name;
                if (!file_exists($target_dir)) {
                    mkdir($target_dir, 0755, true);
                }
                $save_path = $target_dir . '/' . $save_filename;
            } else {
                $save_path = $batch_dir . '/' . $save_filename;
            }
        } else {
            $save_path = $batch_dir . '/' . $save_filename;
        }
        
        // 移动文件
        error_log('upload_dicom.php - 尝试移动文件: ' . $file_tmp . ' -> ' . $save_path);
        if (!move_uploaded_file($file_tmp, $save_path)) {
            $errors[] = "文件 {$file_name} 保存失败";
            error_log('upload_dicom.php - 错误: 文件 ' . $file_name . ' 保存失败');
            continue;
        }
        error_log('upload_dicom.php - 文件保存成功: ' . $save_path);
        
        // 计算相对于网站根目录的路径
        $relative_file_path = str_replace(__DIR__ . '/../../', '', $save_path);
        
        // 尝试解析DICOM元数据（简单解析，不依赖外部库）
        $dicom_info = [
            'study_instance_uid' => null,
            'series_instance_uid' => null,
            'sop_instance_uid' => null,
            'modality' => null,
            'patient_name' => null,
            'study_date' => null,
            'study_description' => null,
            'series_description' => null,
            'institution_name' => null
        ];
        
        if ($is_dicom) {
            $dicom_info = parseDicomBasicInfo($save_path);
        }
        
        // 插入数据库记录
        $stmt = $db->prepare("
            INSERT INTO patient_dicom_images 
            (patient_id, study_instance_uid, series_instance_uid, sop_instance_uid,
             folder_name, file_name, file_path, file_size, file_type, modality,
             patient_name_dicom, study_date, study_description, series_description,
             institution_name, upload_batch_id, notes)
            VALUES 
            (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
        ");
        
        $stmt->execute([
            $patient_id,
            $dicom_info['study_instance_uid'],
            $dicom_info['series_instance_uid'],
            $dicom_info['sop_instance_uid'],
            $folder_name ?: ($relative_path ? dirname($relative_path) : null),
            $file_name,
            $relative_file_path,
            $file_size,
            $detected_type,
            $dicom_info['modality'],
            $dicom_info['patient_name'],
            $dicom_info['study_date'],
            $dicom_info['study_description'],
            $dicom_info['series_description'],
            $dicom_info['institution_name'],
            $batch_id,
            $notes
        ]);
        
        $uploaded_count++;
        $total_size += $file_size;
        $uploaded_files[] = [
            'name' => $file_name,
            'size' => $file_size,
            'type' => $detected_type
        ];
    }
    
    if ($uploaded_count === 0) {
        $db->rollBack();
        error_log('upload_dicom.php - 错误: 没有成功上传任何文件');
        jsonResponse(false, '没有成功上传任何文件', ['errors' => $errors]);
    }
    
    $db->commit();
    
    error_log('upload_dicom.php - 上传完成，成功: ' . $uploaded_count . ' 个文件');
    
    jsonResponse(true, "上传成功，共 {$uploaded_count} 个文件", [
        'batch_id' => $batch_id,
        'uploaded_count' => $uploaded_count,
        'total_size' => $total_size,
        'total_size_formatted' => formatFileSize($total_size),
        'files' => $uploaded_files,
        'errors' => $errors,
        'debug_info' => [
            'patient_id' => $patient_id,
            'batch_dir' => $batch_dir,
            'base_upload_dir' => $base_upload_dir
        ]
    ]);
    
} catch (PDOException $e) {
    if (isset($db) && $db->inTransaction()) {
        $db->rollBack();
    }
    error_log('DICOM上传错误: ' . $e->getMessage());
    jsonResponse(false, '上传失败，数据库错误: ' . $e->getMessage());
} catch (Exception $e) {
    if (isset($db) && $db->inTransaction()) {
        $db->rollBack();
    }
    error_log('DICOM上传异常: ' . $e->getMessage());
    jsonResponse(false, '上传失败: ' . $e->getMessage());
}

/**
 * 简单解析DICOM基本信息（不依赖外部库）
 */
function parseDicomBasicInfo($file_path) {
    $info = [
        'study_instance_uid' => null,
        'series_instance_uid' => null,
        'sop_instance_uid' => null,
        'modality' => null,
        'patient_name' => null,
        'study_date' => null,
        'study_description' => null,
        'series_description' => null,
        'institution_name' => null
    ];
    
    // 定义要查找的DICOM标签
    $tags = [
        '00080060' => 'modality',           // Modality
        '00080020' => 'study_date',         // Study Date
        '00080080' => 'institution_name',   // Institution Name
        '00081030' => 'study_description',  // Study Description
        '0008103E' => 'series_description', // Series Description
        '00100010' => 'patient_name',       // Patient's Name
        '0020000D' => 'study_instance_uid', // Study Instance UID
        '0020000E' => 'series_instance_uid',// Series Instance UID
        '00080018' => 'sop_instance_uid'    // SOP Instance UID
    ];
    
    try {
        $fp = fopen($file_path, 'rb');
        if (!$fp) return $info;
        
        // 跳过128字节preamble和4字节DICM
        fseek($fp, 132);
        
        // 读取一定数量的数据（限制读取大小以提高性能）
        $data = fread($fp, 65536); // 读取64KB
        fclose($fp);
        
        // 简单的标签搜索
        foreach ($tags as $tag => $field) {
            $group = substr($tag, 0, 4);
            $element = substr($tag, 4, 4);
            
            // DICOM标签是小端序存储
            $search = pack('v', hexdec($group)) . pack('v', hexdec($element));
            $pos = strpos($data, $search);
            
            if ($pos !== false) {
                // 找到标签，尝试读取值
                $value_pos = $pos + 4;
                
                // 读取VR（Value Representation）
                $vr = substr($data, $value_pos, 2);
                
                // 根据VR类型确定值长度的位置
                $short_vrs = ['AE', 'AS', 'AT', 'CS', 'DA', 'DS', 'DT', 'FL', 'FD', 
                              'IS', 'LO', 'LT', 'PN', 'SH', 'SL', 'SS', 'ST', 'TM', 
                              'UI', 'UL', 'US'];
                
                if (in_array($vr, $short_vrs)) {
                    // 短格式：VR(2) + Length(2) + Value
                    $length = unpack('v', substr($data, $value_pos + 2, 2))[1];
                    $value_start = $value_pos + 4;
                } else {
                    // 长格式：VR(2) + Reserved(2) + Length(4) + Value
                    $length = unpack('V', substr($data, $value_pos + 4, 4))[1];
                    $value_start = $value_pos + 8;
                }
                
                if ($length > 0 && $length < 1000) {
                    $value = trim(substr($data, $value_start, $length));
                    $value = str_replace("\0", '', $value); // 移除null字符
                    
                    // 处理特殊字段
                    if ($field === 'study_date' && strlen($value) === 8) {
                        $value = substr($value, 0, 4) . '-' . substr($value, 4, 2) . '-' . substr($value, 6, 2);
                    }
                    
                    $info[$field] = $value;
                }
            }
        }
        
    } catch (Exception $e) {
        error_log('解析DICOM信息错误: ' . $e->getMessage());
    }
    
    return $info;
}

/**
 * 格式化文件大小
 */
function formatFileSize($bytes) {
    if ($bytes >= 1073741824) {
        return number_format($bytes / 1073741824, 2) . ' GB';
    } elseif ($bytes >= 1048576) {
        return number_format($bytes / 1048576, 2) . ' MB';
    } elseif ($bytes >= 1024) {
        return number_format($bytes / 1024, 2) . ' KB';
    } else {
        return $bytes . ' B';
    }
}

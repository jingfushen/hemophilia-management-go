<?php
// 注射记录相关 API 接口

require_once 'config.php';

// 确保CORS头部已设置（在config.php中已处理）

$method = $_SERVER['REQUEST_METHOD'];
$action = isset($_GET['action']) ? $_GET['action'] : '';

switch ($method) {
    case 'GET':
        switch ($action) {
            case 'list':
                // 获取注射记录列表
                getRecordList();
                break;

            case 'patient':
                // 获取指定患者的注射记录
                $patientId = isset($_GET['patientId']) ? intval($_GET['patientId']) : 0;
                getPatientRecords($patientId);
                break;

            case 'detail':
                // 获取记录详情
                $recordId = isset($_GET['id']) ? intval($_GET['id']) : 0;
                getRecordDetail($recordId);
                break;

            case 'stats':
                // 获取注射统计
                getRecordStats();
                break;

            default:
                jsonResponse(false, null, '未知操作');
        }
        break;

    case 'POST':
        $data = json_decode(file_get_contents('php://input'), true);

        switch ($action) {
            case 'create':
                // 创建注射记录
                createRecord($data);
                break;

            case 'update':
                // 更新注射记录
                $recordId = isset($_GET['id']) ? intval($_GET['id']) : 0;
                updateRecord($recordId, $data);
                break;

            default:
                jsonResponse(false, null, '未知操作');
        }
        break;

    case 'DELETE':
        // 删除注射记录
        $recordId = isset($_GET['id']) ? intval($_GET['id']) : 0;
        deleteRecord($recordId);
        break;

    default:
        jsonResponse(false, null, '不支持的请求方法');
}

// 获取注射记录列表
function getRecordList() {
    $pdo = getDBConnection();

    $page = isset($_GET['page']) ? intval($_GET['page']) : 1;
    $pageSize = isset($_GET['pageSize']) ? intval($_GET['pageSize']) : 20;
    $offset = ($page - 1) * $pageSize;

    $patientName = isset($_GET['patientName']) ? $_GET['patientName'] : '';
    $factorType = isset($_GET['factorType']) ? $_GET['factorType'] : '';
    $dateFrom = isset($_GET['dateFrom']) ? $_GET['dateFrom'] : '';
    $dateTo = isset($_GET['dateTo']) ? $_GET['dateTo'] : '';

    try {
        $whereClause = "WHERE 1=1";
        $params = [];

        if ($patientName) {
            $whereClause .= " AND p.name LIKE ?";
            $params[] = "%$patientName%";
        }

        if ($factorType) {
            $whereClause .= " AND ir.factor_type = ?";
            $params[] = $factorType;
        }

        if ($dateFrom) {
            $whereClause .= " AND ir.injection_time >= ?";
            $params[] = $dateFrom . ' 00:00:00';
        }

        if ($dateTo) {
            $whereClause .= " AND ir.injection_time <= ?";
            $params[] = $dateTo . ' 23:59:59';
        }

        // 获取总数
        $countSql = "SELECT COUNT(*) as total FROM injection_records ir JOIN patients p ON ir.patient_id = p.id $whereClause";
        $countStmt = $pdo->prepare($countSql);
        $countStmt->execute($params);
        $total = $countStmt->fetch()['total'];

        // 获取分页数据
        $sql = "SELECT ir.id, ir.patient_id, p.name as patient_name, ir.injection_time, ir.injection_dosage, ir.factor_type, ir.post_injection_activity, ir.injection_site, ir.notes, ir.recorded_by, ir.created_at FROM injection_records ir JOIN patients p ON ir.patient_id = p.id $whereClause ORDER BY ir.injection_time DESC LIMIT ? OFFSET ?";
        $params[] = $pageSize;
        $params[] = $offset;

        $stmt = $pdo->prepare($sql);
        $stmt->execute($params);
        $records = $stmt->fetchAll();

        jsonResponse(true, [
            'list' => $records,
            'total' => $total,
            'page' => $page,
            'pageSize' => $pageSize
        ]);
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取注射记录失败: ' . $e->getMessage());
    }
}

// 获取指定患者的注射记录
function getPatientRecords($patientId) {
    if (!$patientId) {
        jsonResponse(false, null, '患者ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("SELECT ir.*, p.name as patient_name FROM injection_records ir JOIN patients p ON ir.patient_id = p.id WHERE ir.patient_id = ? ORDER BY ir.injection_time DESC");
        $stmt->execute([$patientId]);
        $records = $stmt->fetchAll();

        jsonResponse(true, $records);
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取患者注射记录失败: ' . $e->getMessage());
    }
}

// 获取记录详情
function getRecordDetail($recordId) {
    if (!$recordId) {
        jsonResponse(false, null, '记录ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("SELECT ir.*, p.name as patient_name FROM injection_records ir JOIN patients p ON ir.patient_id = p.id WHERE ir.id = ?");
        $stmt->execute([$recordId]);
        $record = $stmt->fetch();

        if ($record) {
            jsonResponse(true, $record);
        } else {
            jsonResponse(false, null, '记录不存在');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取记录详情失败: ' . $e->getMessage());
    }
}

// 获取注射统计
function getRecordStats() {
    $pdo = getDBConnection();

    try {
        // 总注射记录数
        $totalStmt = $pdo->query("SELECT COUNT(*) as count FROM injection_records");
        $totalRecords = $totalStmt->fetch()['count'];

        // 今日注射数
        $today = date('Y-m-d');
        $todayStmt = $pdo->prepare("SELECT COUNT(*) as count FROM injection_records WHERE DATE(injection_time) = ?");
        $todayStmt->execute([$today]);
        $todayRecords = $todayStmt->fetch()['count'];

        // 各因子类型统计
        $typeStmt = $pdo->query("SELECT factor_type, COUNT(*) as count FROM injection_records GROUP BY factor_type");
        $typeStats = $typeStmt->fetchAll();

        // 最近7天注射数
        $weekStmt = $pdo->query("SELECT DATE(injection_time) as date, COUNT(*) as count FROM injection_records WHERE injection_time >= DATE_SUB(NOW(), INTERVAL 7 DAY) GROUP BY DATE(injection_time) ORDER BY date DESC");
        $weekStats = $weekStmt->fetchAll();

        jsonResponse(true, [
            'totalRecords' => $totalRecords,
            'todayRecords' => $todayRecords,
            'typeStats' => $typeStats,
            'weekStats' => $weekStats
        ]);
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取统计数据失败: ' . $e->getMessage());
    }
}

// 创建注射记录
function createRecord($data) {
    if (!isset($data['patient_id']) || !isset($data['injection_time'])) {
        jsonResponse(false, null, '患者ID和注射时间不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("INSERT INTO injection_records (patient_id, injection_time, injection_dosage, factor_type, post_injection_activity, injection_site, notes, recorded_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?)");

        $result = $stmt->execute([
            $data['patient_id'],
            $data['injection_time'],
            $data['injection_dosage'] ?? 0,
            $data['factor_type'] ?? 'VIII',
            $data['post_injection_activity'] ?? null,
            $data['injection_site'] ?? '规律性替代治疗',
            $data['notes'] ?? '',
            $data['recorded_by'] ?? null
        ]);

        if ($result) {
            jsonResponse(true, ['id' => $pdo->lastInsertId()], '注射记录创建成功');
        } else {
            jsonResponse(false, null, '注射记录创建失败');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '创建注射记录失败: ' . $e->getMessage());
    }
}

// 更新注射记录
function updateRecord($recordId, $data) {
    if (!$recordId) {
        jsonResponse(false, null, '记录ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $fields = [];
        $params = [];

        $allowedFields = ['injection_time', 'injection_dosage', 'factor_type', 'post_injection_activity', 'injection_site', 'notes', 'recorded_by'];

        foreach ($allowedFields as $field) {
            if (isset($data[$field])) {
                $fields[] = "$field = ?";
                $params[] = $data[$field];
            }
        }

        if (empty($fields)) {
            jsonResponse(false, null, '没有要更新的字段');
        }

        $params[] = $recordId;
        $sql = "UPDATE injection_records SET " . implode(', ', $fields) . " WHERE id = ?";

        $stmt = $pdo->prepare($sql);
        $result = $stmt->execute($params);

        if ($result) {
            jsonResponse(true, null, '注射记录更新成功');
        } else {
            jsonResponse(false, null, '注射记录更新失败');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '更新注射记录失败: ' . $e->getMessage());
    }
}

// 删除注射记录
function deleteRecord($recordId) {
    if (!$recordId) {
        jsonResponse(false, null, '记录ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("DELETE FROM injection_records WHERE id = ?");
        $result = $stmt->execute([$recordId]);

        if ($result) {
            jsonResponse(true, null, '注射记录删除成功');
        } else {
            jsonResponse(false, null, '注射记录删除失败');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '删除注射记录失败: ' . $e->getMessage());
    }
}
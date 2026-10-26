<?php
// 患者相关 API 接口

require_once 'config.php';

// 确保CORS头部已设置（在config.php中已处理）

$method = $_SERVER['REQUEST_METHOD'];
$action = isset($_GET['action']) ? $_GET['action'] : '';

switch ($method) {
    case 'GET':
        switch ($action) {
            case 'list':
                // 获取患者列表
                getPatientList();
                break;

            case 'detail':
                // 获取患者详情
                $patientId = isset($_GET['id']) ? intval($_GET['id']) : 0;
                getPatientDetail($patientId);
                break;

            case 'search':
                // 搜索患者
                searchPatients();
                break;

            case 'stats':
                // 获取患者统计数据
                getPatientStats();
                break;

            default:
                jsonResponse(false, null, '未知操作');
        }
        break;

    case 'POST':
        $data = json_decode(file_get_contents('php://input'), true);

        switch ($action) {
            case 'create':
                // 创建患者
                createPatient($data);
                break;

            case 'update':
                // 更新患者
                $patientId = isset($_GET['id']) ? intval($_GET['id']) : 0;
                updatePatient($patientId, $data);
                break;

            default:
                jsonResponse(false, null, '未知操作');
        }
        break;

    case 'DELETE':
        // 删除患者
        $patientId = isset($_GET['id']) ? intval($_GET['id']) : 0;
        deletePatient($patientId);
        break;

    default:
        jsonResponse(false, null, '不支持的请求方法');
}

// 获取患者列表
function getPatientList() {
    $pdo = getDBConnection();

    $page = isset($_GET['page']) ? intval($_GET['page']) : 1;
    $pageSize = isset($_GET['pageSize']) ? intval($_GET['pageSize']) : 20;
    $offset = ($page - 1) * $pageSize;

    try {
        // 获取总数
        $countStmt = $pdo->query("SELECT COUNT(*) as total FROM patients");
        $total = $countStmt->fetch()['total'];

        // 获取分页数据
        $stmt = $pdo->prepare("SELECT id, phone, name, gender, age, hemophilia_type, province, city, baseline_activity, half_life, recovery_rate, weight, inhibitor, registration_date FROM patients ORDER BY id DESC LIMIT ? OFFSET ?");
        $stmt->execute([$pageSize, $offset]);
        $patients = $stmt->fetchAll();

        jsonResponse(true, [
            'list' => $patients,
            'total' => $total,
            'page' => $page,
            'pageSize' => $pageSize
        ]);
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取患者列表失败: ' . $e->getMessage());
    }
}

// 获取患者详情
function getPatientDetail($patientId) {
    if (!$patientId) {
        jsonResponse(false, null, '患者ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("SELECT * FROM patients WHERE id = ?");
        $stmt->execute([$patientId]);
        $patient = $stmt->fetch();

        if ($patient) {
            unset($patient['password']);
            jsonResponse(true, $patient);
        } else {
            jsonResponse(false, null, '患者不存在');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取患者详情失败: ' . $e->getMessage());
    }
}

// 搜索患者
function searchPatients() {
    $pdo = getDBConnection();

    $keyword = isset($_GET['keyword']) ? $_GET['keyword'] : '';
    $type = isset($_GET['type']) ? $_GET['type'] : '';

    try {
        $sql = "SELECT id, phone, name, gender, age, hemophilia_type, province, city, baseline_activity, half_life, recovery_rate, weight, inhibitor FROM patients WHERE 1=1";
        $params = [];

        if ($keyword) {
            $sql .= " AND (name LIKE ? OR phone LIKE ?)";
            $params[] = "%$keyword%";
            $params[] = "%$keyword%";
        }

        if ($type) {
            $sql .= " AND hemophilia_type = ?";
            $params[] = $type;
        }

        $sql .= " ORDER BY id DESC";

        $stmt = $pdo->prepare($sql);
        $stmt->execute($params);
        $patients = $stmt->fetchAll();

        jsonResponse(true, $patients);
    } catch (PDOException $e) {
        jsonResponse(false, null, '搜索患者失败: ' . $e->getMessage());
    }
}

// 获取患者统计数据
function getPatientStats() {
    $pdo = getDBConnection();

    try {
        // 总患者数
        $totalStmt = $pdo->query("SELECT COUNT(*) as count FROM patients");
        $totalPatients = $totalStmt->fetch()['count'];

        // 低活性患者数（活性低于5%）
        $lowActivityStmt = $pdo->query("SELECT COUNT(*) as count FROM patients WHERE baseline_activity < 5");
        $lowActivityPatients = $lowActivityStmt->fetch()['count'];

        // 各类型患者数
        $typeStmt = $pdo->query("SELECT hemophilia_type, COUNT(*) as count FROM patients GROUP BY hemophilia_type");
        $typeStats = $typeStmt->fetchAll();

        jsonResponse(true, [
            'totalPatients' => $totalPatients,
            'lowActivityPatients' => $lowActivityPatients,
            'typeStats' => $typeStats
        ]);
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取统计数据失败: ' . $e->getMessage());
    }
}

// 创建患者
function createPatient($data) {
    if (!isset($data['phone']) || !isset($data['name'])) {
        jsonResponse(false, null, '手机号和姓名不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("INSERT INTO patients (phone, password, name, gender, age, hemophilia_type, province, city, baseline_activity, half_life, recovery_rate, weight, inhibitor) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)");

        $result = $stmt->execute([
            $data['phone'],
            password_hash($data['password'] ?? '123456', PASSWORD_DEFAULT),
            $data['name'],
            $data['gender'] ?? 'male',
            $data['age'] ?? 0,
            $data['hemophilia_type'] ?? 'A',
            $data['province'] ?? '',
            $data['city'] ?? '',
            $data['baseline_activity'] ?? 0,
            $data['half_life'] ?? null,
            $data['recovery_rate'] ?? null,
            $data['weight'] ?? 0,
            $data['inhibitor'] ?? 0
        ]);

        if ($result) {
            jsonResponse(true, ['id' => $pdo->lastInsertId()], '患者创建成功');
        } else {
            jsonResponse(false, null, '患者创建失败');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '创建患者失败: ' . $e->getMessage());
    }
}

// 更新患者
function updatePatient($patientId, $data) {
    if (!$patientId) {
        jsonResponse(false, null, '患者ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $fields = [];
        $params = [];

        $allowedFields = ['phone', 'name', 'gender', 'age', 'hemophilia_type', 'province', 'city', 'baseline_activity', 'half_life', 'recovery_rate', 'weight', 'inhibitor'];

        foreach ($allowedFields as $field) {
            if (isset($data[$field])) {
                $fields[] = "$field = ?";
                $params[] = $data[$field];
            }
        }

        if (empty($fields)) {
            jsonResponse(false, null, '没有要更新的字段');
        }

        $params[] = $patientId;
        $sql = "UPDATE patients SET " . implode(', ', $fields) . " WHERE id = ?";

        $stmt = $pdo->prepare($sql);
        $result = $stmt->execute($params);

        if ($result) {
            jsonResponse(true, null, '患者更新成功');
        } else {
            jsonResponse(false, null, '患者更新失败');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '更新患者失败: ' . $e->getMessage());
    }
}

// 删除患者
function deletePatient($patientId) {
    if (!$patientId) {
        jsonResponse(false, null, '患者ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("DELETE FROM patients WHERE id = ?");
        $result = $stmt->execute([$patientId]);

        if ($result) {
            jsonResponse(true, null, '患者删除成功');
        } else {
            jsonResponse(false, null, '患者删除失败');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '删除患者失败: ' . $e->getMessage());
    }
}
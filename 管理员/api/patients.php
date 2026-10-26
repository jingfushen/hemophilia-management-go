<?php
// 患者管理 API 接口

require_once 'config.php';

$method = $_SERVER['REQUEST_METHOD'];
$action = isset($_GET['action']) ? $_GET['action'] : '';

switch ($method) {
    case 'GET':
        switch ($action) {
            case 'list':
                getPatientList();
                break;

            case 'detail':
                $patientId = isset($_GET['id']) ? intval($_GET['id']) : 0;
                getPatientDetail($patientId);
                break;

            default:
                jsonResponse(false, null, '未知操作');
        }
        break;

    case 'POST':
        $data = json_decode(file_get_contents('php://input'), true);

        switch ($action) {
            case 'create':
                createPatient($data);
                break;

            case 'update':
                $patientId = isset($_GET['id']) ? intval($_GET['id']) : 0;
                updatePatient($patientId, $data);
                break;

            default:
                jsonResponse(false, null, '未知操作');
        }
        break;

    case 'DELETE':
        $patientId = isset($_GET['id']) ? intval($_GET['id']) : 0;
        deletePatient($patientId);
        break;

    default:
        jsonResponse(false, null, '不支持的请求方法');
}

// 获取患者列表
function getPatientList() {
    $pdo = getDBConnection();

    $search = isset($_GET['search']) ? $_GET['search'] : '';
    $type = isset($_GET['type']) ? $_GET['type'] : '';
    $province = isset($_GET['province']) ? $_GET['province'] : '';

    try {
        $sql = "SELECT id, name, phone, gender, age, hemophilia_type, province, city, weight, baseline_activity, registration_date FROM patients WHERE 1=1";
        $params = [];

        if ($search) {
            $sql .= " AND (name LIKE ? OR phone LIKE ?)";
            $params[] = "%$search%";
            $params[] = "%$search%";
        }

        if ($type) {
            $sql .= " AND hemophilia_type = ?";
            $params[] = $type;
        }

        if ($province) {
            $sql .= " AND province = ?";
            $params[] = $province;
        }

        $sql .= " ORDER BY id DESC";

        $stmt = $pdo->prepare($sql);
        $stmt->execute($params);
        $patients = $stmt->fetchAll();

        jsonResponse(true, $patients);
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

// 创建患者
function createPatient($data) {
    if (!isset($data['name']) || !isset($data['phone'])) {
        jsonResponse(false, null, '姓名和手机号不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("INSERT INTO patients (phone, password, name, gender, age, hemophilia_type, province, city, weight, baseline_activity, half_life, recovery_rate, inhibitor) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)");

        $result = $stmt->execute([
            $data['phone'],
            $data['password'] ?? '123456',
            $data['name'],
            $data['gender'] ?? 'male',
            $data['age'] ?? 0,
            $data['hemophilia_type'] ?? 'A',
            $data['province'] ?? '',
            $data['city'] ?? '',
            $data['weight'] ?? 0,
            $data['baseline_activity'] ?? 0,
            $data['half_life'] ?? null,
            $data['recovery_rate'] ?? null,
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

        $allowedFields = ['phone', 'name', 'gender', 'age', 'hemophilia_type', 'province', 'city', 'weight', 'baseline_activity', 'half_life', 'recovery_rate', 'inhibitor'];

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

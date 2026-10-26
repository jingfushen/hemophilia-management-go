<?php
// 医生管理 API 接口

require_once 'config.php';

$method = $_SERVER['REQUEST_METHOD'];
$action = isset($_GET['action']) ? $_GET['action'] : '';

switch ($method) {
    case 'GET':
        switch ($action) {
            case 'list':
                getDoctorList();
                break;

            case 'detail':
                $doctorId = isset($_GET['id']) ? intval($_GET['id']) : 0;
                getDoctorDetail($doctorId);
                break;

            default:
                jsonResponse(false, null, '未知操作');
        }
        break;

    case 'POST':
        $data = json_decode(file_get_contents('php://input'), true);

        switch ($action) {
            case 'create':
                createDoctor($data);
                break;

            case 'update':
                $doctorId = isset($_GET['id']) ? intval($_GET['id']) : 0;
                updateDoctor($doctorId, $data);
                break;

            default:
                jsonResponse(false, null, '未知操作');
        }
        break;

    case 'DELETE':
        $doctorId = isset($_GET['id']) ? intval($_GET['id']) : 0;
        deleteDoctor($doctorId);
        break;

    default:
        jsonResponse(false, null, '不支持的请求方法');
}

// 获取医生列表
function getDoctorList() {
    $pdo = getDBConnection();

    $search = isset($_GET['search']) ? $_GET['search'] : '';
    $hospital = isset($_GET['hospital']) ? $_GET['hospital'] : '';

    try {
        $sql = "SELECT id, name, phone, hospital, department, status, created_at FROM doctors WHERE 1=1";
        $params = [];

        if ($search) {
            $sql .= " AND (name LIKE ? OR phone LIKE ?)";
            $params[] = "%$search%";
            $params[] = "%$search%";
        }

        if ($hospital) {
            $sql .= " AND hospital = ?";
            $params[] = $hospital;
        }

        $sql .= " ORDER BY id DESC";

        $stmt = $pdo->prepare($sql);
        $stmt->execute($params);
        $doctors = $stmt->fetchAll();

        jsonResponse(true, $doctors);
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取医生列表失败: ' . $e->getMessage());
    }
}

// 获取医生详情
function getDoctorDetail($doctorId) {
    if (!$doctorId) {
        jsonResponse(false, null, '医生ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("SELECT id, name, phone, hospital, department, status, created_at FROM doctors WHERE id = ?");
        $stmt->execute([$doctorId]);
        $doctor = $stmt->fetch();

        if ($doctor) {
            jsonResponse(true, $doctor);
        } else {
            jsonResponse(false, null, '医生不存在');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取医生详情失败: ' . $e->getMessage());
    }
}

// 创建医生
function createDoctor($data) {
    if (!isset($data['name']) || !isset($data['phone'])) {
        jsonResponse(false, null, '姓名和手机号不能为空');
    }

    $pdo = getDBConnection();

    try {
        // 对密码进行哈希处理
        $plainPassword = $data['password'] ?? '123456';
        $hashedPassword = password_hash($plainPassword, PASSWORD_DEFAULT);

        $stmt = $pdo->prepare("INSERT INTO doctors (phone, password, name, hospital, department, status) VALUES (?, ?, ?, ?, ?, ?)");

        $result = $stmt->execute([
            $data['phone'],
            $hashedPassword,
            $data['name'],
            $data['hospital'] ?? '',
            $data['department'] ?? '',
            $data['status'] ?? 1
        ]);

        if ($result) {
            jsonResponse(true, ['id' => $pdo->lastInsertId()], '医生创建成功');
        } else {
            jsonResponse(false, null, '医生创建失败');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '创建医生失败: ' . $e->getMessage());
    }
}

// 更新医生
function updateDoctor($doctorId, $data) {
    if (!$doctorId) {
        jsonResponse(false, null, '医生ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $fields = [];
        $params = [];

        $allowedFields = ['phone', 'name', 'hospital', 'department', 'status'];

        foreach ($allowedFields as $field) {
            if (isset($data[$field])) {
                $fields[] = "$field = ?";
                $params[] = $data[$field];
            }
        }

        // 如果提供了密码，进行哈希处理
        if (isset($data['password']) && !empty($data['password'])) {
            $fields[] = "password = ?";
            $params[] = password_hash($data['password'], PASSWORD_DEFAULT);
        }

        if (empty($fields)) {
            jsonResponse(false, null, '没有要更新的字段');
        }

        $params[] = $doctorId;
        $sql = "UPDATE doctors SET " . implode(', ', $fields) . " WHERE id = ?";

        $stmt = $pdo->prepare($sql);
        $result = $stmt->execute($params);

        if ($result) {
            jsonResponse(true, null, '医生更新成功');
        } else {
            jsonResponse(false, null, '医生更新失败');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '更新医生失败: ' . $e->getMessage());
    }
}

// 删除医生
function deleteDoctor($doctorId) {
    if (!$doctorId) {
        jsonResponse(false, null, '医生ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("DELETE FROM doctors WHERE id = ?");
        $result = $stmt->execute([$doctorId]);

        if ($result) {
            jsonResponse(true, null, '医生删除成功');
        } else {
            jsonResponse(false, null, '医生删除失败');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '删除医生失败: ' . $e->getMessage());
    }
}

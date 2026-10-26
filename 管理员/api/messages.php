<?php
// 留言管理 API 接口

require_once 'config.php';

$method = $_SERVER['REQUEST_METHOD'];
$action = isset($_GET['action']) ? $_GET['action'] : '';

switch ($method) {
    case 'GET':
        switch ($action) {
            case 'list':
                getMessageList();
                break;

            case 'detail':
                $messageId = isset($_GET['id']) ? intval($_GET['id']) : 0;
                getMessageDetail($messageId);
                break;

            default:
                jsonResponse(false, null, '未知操作');
        }
        break;

    case 'POST':
        $data = json_decode(file_get_contents('php://input'), true);

        switch ($action) {
            case 'reply':
                $messageId = isset($_GET['id']) ? intval($_GET['id']) : 0;
                replyMessage($messageId, $data);
                break;

            default:
                jsonResponse(false, null, '未知操作');
        }
        break;

    case 'DELETE':
        $messageId = isset($_GET['id']) ? intval($_GET['id']) : 0;
        deleteMessage($messageId);
        break;

    default:
        jsonResponse(false, null, '不支持的请求方法');
}

// 获取留言列表
function getMessageList() {
    $pdo = getDBConnection();

    $department = isset($_GET['department']) ? $_GET['department'] : '';
    $status = isset($_GET['status']) ? $_GET['status'] : '';

    try {
        $sql = "SELECT pm.*, d.name as doctor_name, dr.reply_content, dr.created_at as reply_time 
                FROM patient_messages pm 
                LEFT JOIN doctor_replies dr ON pm.id = dr.message_id 
                LEFT JOIN doctors d ON dr.doctor_id = d.id 
                WHERE 1=1";
        $params = [];

        if ($department) {
            $sql .= " AND pm.department = ?";
            $params[] = $department;
        }

        if ($status) {
            $sql .= " AND pm.status = ?";
            $params[] = $status;
        }

        $sql .= " ORDER BY pm.created_at DESC";

        $stmt = $pdo->prepare($sql);
        $stmt->execute($params);
        $messages = $stmt->fetchAll();

        jsonResponse(true, $messages);
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取留言列表失败: ' . $e->getMessage());
    }
}

// 获取留言详情
function getMessageDetail($messageId) {
    if (!$messageId) {
        jsonResponse(false, null, '留言ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("SELECT pm.*, d.name as doctor_name, dr.reply_content, dr.created_at as reply_time 
                              FROM patient_messages pm 
                              LEFT JOIN doctor_replies dr ON pm.id = dr.message_id 
                              LEFT JOIN doctors d ON dr.doctor_id = d.id 
                              WHERE pm.id = ?");
        $stmt->execute([$messageId]);
        $message = $stmt->fetch();

        if ($message) {
            jsonResponse(true, $message);
        } else {
            jsonResponse(false, null, '留言不存在');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '获取留言详情失败: ' . $e->getMessage());
    }
}

// 回复留言
function replyMessage($messageId, $data) {
    if (!$messageId) {
        jsonResponse(false, null, '留言ID不能为空');
    }

    if (!isset($data['doctor_id']) || !isset($data['reply_content'])) {
        jsonResponse(false, null, '医生ID和回复内容不能为空');
    }

    $pdo = getDBConnection();

    try {
        // 开始事务
        $pdo->beginTransaction();

        // 插入回复
        $replyStmt = $pdo->prepare("INSERT INTO doctor_replies (message_id, doctor_id, reply_content) VALUES (?, ?, ?)");
        $replyStmt->execute([
            $messageId,
            $data['doctor_id'],
            $data['reply_content']
        ]);

        // 更新留言状态
        $updateStmt = $pdo->prepare("UPDATE patient_messages SET status = 'replied' WHERE id = ?");
        $updateStmt->execute([$messageId]);

        $pdo->commit();

        jsonResponse(true, null, '回复成功');
    } catch (PDOException $e) {
        $pdo->rollBack();
        jsonResponse(false, null, '回复失败: ' . $e->getMessage());
    }
}

// 删除留言
function deleteMessage($messageId) {
    if (!$messageId) {
        jsonResponse(false, null, '留言ID不能为空');
    }

    $pdo = getDBConnection();

    try {
        $stmt = $pdo->prepare("DELETE FROM patient_messages WHERE id = ?");
        $result = $stmt->execute([$messageId]);

        if ($result) {
            jsonResponse(true, null, '留言删除成功');
        } else {
            jsonResponse(false, null, '留言删除失败');
        }
    } catch (PDOException $e) {
        jsonResponse(false, null, '删除留言失败: ' . $e->getMessage());
    }
}

<?php
// 初始化管理员账号 - 独立版本

echo "<h2>初始化管理员账号</h2>";
echo "<pre>";

// 数据库配置：通过环境变量提供，禁止把口令写进仓库。
define('DB_HOST', getenv('DB_HOST') ?: 'localhost');
define('DB_NAME', getenv('DB_NAME') ?: 'hemophilia_db');
define('DB_USER', getenv('DB_USER') ?: 'hemophilia');
define('DB_PASS', getenv('DB_PASS') !== false ? getenv('DB_PASS') : '');
define('DB_CHARSET', 'utf8mb4');

// 创建数据库连接函数
function getDBConnection() {
    try {
        $pdo = new PDO(
            "mysql:host=" . DB_HOST . ";dbname=" . DB_NAME . ";charset=" . DB_CHARSET,
            DB_USER,
            DB_PASS,
            [
                PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
                PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
                PDO::ATTR_EMULATE_PREPARES => false
            ]
        );
        return $pdo;
    } catch (PDOException $e) {
        throw new Exception('数据库连接失败: ' . $e->getMessage());
    }
}

try {
    $pdo = getDBConnection();
    echo "✓ 数据库连接成功!\n\n";
    
    // 检查是否已有管理员
    $stmt = $pdo->query("SELECT COUNT(*) FROM admins");
    $count = $stmt->fetchColumn();
    
    if ($count > 0) {
        echo "管理员账号已存在，无需初始化。\n";
        echo "当前管理员数量: $count\n";
    } else {
        echo "正在创建默认管理员账号...\n\n";

        $initPassword = getenv('HEMOPHILIA_INIT_PASSWORD') ?: '';
        if (strlen($initPassword) < 8) {
            throw new Exception('请先设置 HEMOPHILIA_INIT_PASSWORD（至少 8 位）再初始化管理员账号');
        }

        // 创建默认管理员
        $admins = [
            [
                'username' => 'admin',
                'password' => password_hash($initPassword, PASSWORD_DEFAULT),
                'name' => '系统管理员',
                'role' => 'super_admin'
            ],
            [
                'username' => 'doctor',
                'password' => password_hash($initPassword, PASSWORD_DEFAULT),
                'name' => '医生管理员',
                'role' => 'doctor'
            ]
        ];
        
        $sql = "INSERT INTO admins (username, password, name, role) VALUES (?, ?, ?, ?)";
        $stmt = $pdo->prepare($sql);
        
        foreach ($admins as $admin) {
            $stmt->execute([
                $admin['username'],
                $admin['password'],
                $admin['name'],
                $admin['role']
            ]);
            echo "✓ 创建管理员: {$admin['name']} (账号: {$admin['username']})\n";
        }
        
        echo "\n✓ 管理员账号初始化完成!\n\n";
        echo "登录信息: 超级管理员/医生管理员的初始密码来自 HEMOPHILIA_INIT_PASSWORD。\n";
    }
    
} catch (Exception $e) {
    echo "✗ 错误: " . $e->getMessage() . "\n";
}

echo "</pre>";

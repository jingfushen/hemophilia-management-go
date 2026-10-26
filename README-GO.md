# 血友病管理系统 Go 服务

本目录是旧 PHP 页面/API 的 Go 重构运行目录。Go 服务会继续提供原有中文页面、静态资源和带 `.php` 后缀的兼容 API，因此前端可以按模块逐步迁移，不需要一次性更改所有链接。

## 环境要求

- Go 1.22 或更高版本
- 生产环境使用 MySQL（迁移命令通过 `github.com/go-sql-driver/mysql` 连接）
- 浏览器直接访问旧页面时，建议用 Go 服务提供静态资源，不要用 `file://` 打开 HTML

依赖由 `go.mod`/`go.sum` 管理，可先执行：

```powershell
go mod download
go test ./...
```

## 一键部署（本机）

本机通过统一启动器运行本项目，入口脚本为 `scripts/deploy-start.sh`（项目内已带
`.project-start.json`，启动器通过 WSL 执行）。首次启动会自动完成：

- 在 `$HOME/.local/share/hemophilia-go/mysql` 初始化一个**私有 MySQL 8 实例**
  （端口 3307，仅监听 127.0.0.1），创建 `hemophilia_db` 并导入 `SQL/hemophilia_db.sql`；
- 执行 `cmd/migrate` 幂等迁移，并创建演示患者/医生/管理员账号；
- 生成运行密钥和账号：`$HOME/.local/share/hemophilia-go/secrets/` 下的
  `auth.secret`、`db.pass`、`mysql-root.pass`、`demo.env`（原生文件系统、权限 600、
  不进入仓库）。私有 MySQL 的 root 口令在首次启动时自动设置，空口令无法登录；
- 在 `127.0.0.1:18082` 前台启动 Go 服务，供启动器托管和停止。患者上传的影像
保存在 `$HOME/.local/share/hemophilia-go/uploads`（原生文件系统、700 权限），不再写入项目所在盘。
可选的本地环境变量（例如 `DEEPSEEK_API_KEY`、`CORS_ALLOWED_ORIGINS`）写在
`$HOME/.local/share/hemophilia-go/env`，启动脚本会自动加载；未配置 AI key 时 AI 聊天接口
返回 503，但其余功能不受影响。

```bash
./scripts/build-server.sh     # 交叉编译 .runtime/bin（Linux）和 bin/*.exe（Windows）
./scripts/deploy-start.sh     # 启动整套服务（启动器和手动启动都用它）
./scripts/deploy-status.sh    # 显示入口、健康状态和演示账号
./scripts/deploy-stop.sh      # 停止 Go 服务；--all 同时停止私有 MySQL
```

访问入口：

- 启动器项目卡片（统一入口，跳转到新版 Flutter 前端）：`http://localhost-a62d72b307.localhost:18001/`
- 新版 Flutter 前端：`http://127.0.0.1:18082/flutter_web/`；旧版页面入口：`http://127.0.0.1:18082/index.html`
- 演示账号保存在 `$HOME/.local/share/hemophilia-go/secrets/demo.env`（也可运行
`./scripts/deploy-status.sh` 查看）。这是本机演示部署，首次登录后请修改密码，
  或按需删除演示账号；不要把这个 MySQL 实例/演示账号暴露到公网。

本机 Go 工具链是 `D:\project-start\.tooling\go\bin\go.exe`（Windows 版），WSL
里没有 `go` 命令，因此 `scripts/build-server.sh` 会根据情况通过 `cmd.exe` 交叉编译；
设置 `HEMOPHILIA_GO_WIN` 可指定其它 `go.exe`。

### 测试

```bash
# 纯单元/契约测试，不需要数据库
go test ./...

# 时区回归测试（需要真实 MySQL；会创建并删除临时表）
TEST_MYSQL_DSN='hemophilia:<密码>@tcp(127.0.0.1:3307)/hemophilia_db?charset=utf8mb4' \
  go test ./tests -run TestMySQLDATETIMERoundTripsWallClock -v
```

WSL 中执行上面的 `go` 命令时，若使用 Windows 版 `go.exe`，需要把环境变量通过
`WSLENV` 转发（例如 `WSLENV=TEST_MYSQL_DSN`）或改用 `cmd.exe` 设置。

## 配置环境变量

复制 `.env.example` 的内容到部署系统的环境配置中，或在当前 PowerShell 会话中逐项设置。服务不会自动读取 `.env` 文件，也不会把密钥写入仓库。

| 变量 | 默认值/示例 | 用途 |
| --- | --- | --- |
| `HTTP_ADDR` | `:8080` | HTTP 监听地址 |
| `STATIC_ROOT` | `.` | 旧 HTML、CSS、JS 和中文目录的静态根目录 |
| `UPLOAD_ROOT` | `./uploads` | DICOM 上传文件根目录；该目录不会被静态文件服务器直接公开 |
| `DB_DSN` | 留空（本地静态启动） | MySQL DSN，例如 `user:password@tcp(127.0.0.1:3306)/hemophilia?parseTime=true&charset=utf8mb4` |
| `AUTH_SECRET` | 必须设置，至少 16 字符 | Bearer token 签名密钥；为空或过短时服务**拒绝启动**；只能放在运行环境的 secret store/环境变量中 |
| `APP_TIME_ZONE` | `Asia/Shanghai` | DATETIME 的墙上时间时区；服务会强制 `parseTime=true` 并把驱动 `loc` 与 MySQL 会话 `time_zone` 固定到该时区 |
| `AUTH_TTL` | `24h` | 登录 token 有效期，使用 Go duration 格式 |
| `CORS_ALLOWED_ORIGINS` | 按部署域名填写 | 允许的跨域来源，多个来源用逗号分隔 |
| `DEEPSEEK_API_KEY` | 留空 | AI 服务密钥；未配置时 AI 接口返回配置错误，不影响其他页面 |
| `DEEPSEEK_BASE_URL` / `DEEPSEEK_MODEL` | `https://api.deepseek.com` / `deepseek-chat` | AI 服务地址和模型 |
| `DEEPSEEK_TIMEOUT` / `DEEPSEEK_MAX_TOKENS` | `60s` / `0` | AI 请求超时和 token 上限 |
| `UPLOAD_MAX_BYTES` / `UPLOAD_TIMEOUT` | `52428800` / `5m` | 上传大小和处理超时 |
| `HTTP_READ_HEADER_TIMEOUT`、`HTTP_READ_TIMEOUT`、`HTTP_WRITE_TIMEOUT`、`HTTP_IDLE_TIMEOUT`、`SHUTDOWN_TIMEOUT` | 见 `.env.example` | HTTP 生命周期超时 |

开发环境可以使用不包含任何真实凭据的临时值，例如：

```powershell
$env:AUTH_SECRET = 'local-development-secret-change-me'
$env:DB_DSN = ''
$env:STATIC_ROOT = (Get-Location).Path
$env:UPLOAD_ROOT = Join-Path (Get-Location) 'uploads'
```

上面的 secret 仅用于本机测试，部署时必须替换为随机值。不要把真实 DeepSeek key、数据库密码或生产 token 写入 `.env.example`、脚本、页面或 Git。

## 数据库迁移

迁移命令只接受 `DB_DSN`，不会替代或删除旧表，也不会创建默认用户：

```powershell
$env:DB_DSN = 'user:password@tcp(127.0.0.1:3306)/hemophilia?parseTime=true&charset=utf8mb4'
go run ./cmd/migrate
```

迁移是幂等的，可在部署升级时重复执行。请在备份数据库、确认连接账号具有所需 DDL 权限后运行。迁移 SQL 文件位于 `migrations/`，运行器实现位于 `internal/migrations/`。

> 时区：旧 PHP 数据按部署地墙上时间（`Asia/Shanghai`）写入 MySQL `DATETIME`。Go 服务会
> 在打开连接时强制 `parseTime=true`，把驱动 `loc` 和 MySQL 会话 `time_zone` 固定到
> `APP_TIME_ZONE`，因此接口读写的 `09:00` 仍然是 `09:00`，不会随 UTC 换算偏移 8 小时。
> 如接入已有数据库并确定其使用其它时区，请通过 `APP_TIME_ZONE` 显式配置。

## 启动服务

在本目录执行：

```powershell
$env:HTTP_ADDR = '127.0.0.1:8080'
$env:STATIC_ROOT = (Get-Location).Path
$env:UPLOAD_ROOT = Join-Path (Get-Location) 'uploads'
$env:AUTH_SECRET = 'local-development-secret-change-me'
go run ./cmd/server
```

然后打开 <http://127.0.0.1:8080/index.html>。配置了 `DB_DSN` 后，启动时会检查数据库连接；不配置数据库时仍可启动静态页面和健康检查，但需要数据库的业务 API 不会成功。

健康检查地址为 `/healthz`。快速验证（不会写入真实密钥或生产数据）：

```powershell
.\scripts\smoke.ps1
```

脚本会运行 Go 测试、临时启动服务并检查 `/healthz` 和首页，结束时自动停止临时进程。它使用进程级临时配置，不会修改 `.env.example` 或用户环境变量。

## 旧 PHP 兼容路径

Go 路由保留旧客户端使用的路径和中文目录别名。登录成功响应中的 `data.token` 是 Bearer token；后续受保护请求必须发送 `Authorization: Bearer <token>`，身份不能通过 URL 查询参数替代。

主要兼容路径包括：

- 认证/资料：`/api/patient_login.php`、`/api/doctor_login.php`、`/api/patient_register.php`、`/api/get_patient_info.php`、`/api/update_patient_info.php`、`/api/get_doctor_info.php`、`/api/update_doctor_info.php`
- 留言：`/api/submit_message.php`、`/api/get_patient_messages.php`、`/api/get_messages.php`、`/api/reply_message.php`、`/api/retract_message.php`
- 注射记录：`/api/add_injection_record.php`、`/api/get_injection_records.php`、`/api/update_injection_record.php`、`/api/delete_injection_record.php`、`/api/export_pdf.php`
- DICOM：`/api/upload_dicom.php`、`/api/get_patient_dicom.php`、`/api/dicom-preview.php`、`/api/dicom-download.php`、`/api/dicom-optimized.php`
- AI：`/api/get_patient_ai_data.php`、`/api/send_ai_message.php`、`/api/send_ai_message_stream.php`
- 管理端/医生管理端：`/管理员/api/*.php`、`/医生管理系统/api/*.php` 以及医生留言页面使用的 `/医生查看留言/api/*.php`

同一组 API 也注册了旧页面常用的 `/患者留言/api/*.php`、`/患者个人信息/api/*.php`、`/患者注射与活性动态/api/*.php` 和 `/血友病专用AI/api/*.php` 别名。响应继续使用旧页面兼容的 `{ success, message, data }` 结构。

### DICOM 删除与留存语义

DICOM 批次删除是软删除：`POST /api/delete_dicom.php` 只将当前患者、当前批次的记录标记为 `status=deleted`，不会物理删除文件，也不应被理解为磁盘空间已经释放。首次成功响应的 `message` 为“影像已隐藏/按留存策略保留”，`data` 会包含 `deletion_mode: "soft"`、`purge_status: "retained"` 和 `already_deleted: false`。同一患者对同一批次重复请求仍返回成功，并将 `already_deleted` 设为 `true`；完全不存在的批次才返回 404。所有状态确认都带有 `patient_id` 条件，不能借此探测其他患者的批次。

上传目录（默认 `UPLOAD_ROOT`）不通过静态文件服务器公开；影像读取必须经过认证的 DICOM 下载/预览接口。永久擦除需要后续实现 outbox/purge 队列来执行留存策略，目前尚未实现，因此服务不会声称文件已被永久擦除或磁盘空间已释放。

`/api/dicom-preview.php` 目前仍返回 1×1 占位 JPEG（与旧 PHP 实现一致，用于兼容旧查看器
的缩略图请求），真正的 DICOM 渲染由旧影像浏览器在前端通过 cornerstone 完成。
`/api/export_pdf.php` 为兼容旧路径保留名称，实际返回可直接打印的可视化 HTML 报告。

### 前端迁移约定

`common/auth.js` 的 `AuthManager.setCurrentUser(user, type, token)` 会保存用户会话和 token，`AuthManager.authFetch(url, options)` 会保留已有请求头并自动加入 `Authorization: Bearer ...`。资料、注射、留言、DICOM、医生、管理员和 AI 页面都通过该封装调用受保护接口；登录请求本身仍使用普通 `fetch`。

旧 PHP 文件仍保留在目录中，便于参考/回退；使用 Go 服务时优先让 Go 直接提供相同的 `.php` URL，以便渐进切换。旧 PHP 配置里的数据库口令已改为**从环境变量读取且不设默认值**（`DB_HOST`/`DB_NAME`/`DB_USER`/`DB_PASS`，初始化密码使用 `HEMOPHILIA_INIT_PASSWORD`），不要再把口令写回文件。旧页面的第三方前端库（Tailwind、Font Awesome、KaTeX、cornerstone/jszip）已本地化到 `assets/vendor/` 和 `医学影像浏览器/vendor/`，CSP 只允许同源资源，内网/离线环境也能打开旧页面。不要把数据库密码、AI key 或 token 放进 HTML、JavaScript、PowerShell 脚本或提交记录。

## Flutter Web 前端重构

### 目录与入口

Flutter Web 客户端的源码位于 `flutter_app/`，发布目录为项目根下的
`flutter_web/`。Go 服务同时托管两套入口：根路径 `/` 默认仍然是旧首页和旧页面，
新客户端从 `/flutter_web/` 进入；构建或部署 Flutter 不会自动改变 `/` 的行为。发布
目录必须是一个完整的 Flutter Web release bundle，不能把 `flutter_app/build/web`
直接配置为生产静态根目录。

Go 的 Flutter 静态处理器对 `flutter_web/` 使用严格的文件白名单（并继续阻断路径
穿越、上传目录和目录列表），只公开运行时确实需要的 Flutter 资源。`*.map`、
`*.symbols`、symbols 目录、源码、配置文件和其他调试产物不得对外提供；构建产物
中的 symbols/maps 即使存在，也不应被视为可下载的发布文件。生产 bundle 还必须把
Flutter 的 CanvasKit、字体和其他 Web runtime 资源打入 `flutter_web/`，不能依赖
`www.gstatic.com` 或 `fonts.gstatic.com` 等外部 CDN；这样才能与 Go handler 的
同源资源白名单和 `connect-src 'self'` CSP 一致。
生产 bundle 必须同时包含本地 Roboto fallback 和本地 Noto Sans CJK SC 字体
`assets/assets/fonts/NotoSansCJKsc-Regular.otf`，避免中文界面在生产环境请求外部字体。

### 角色与功能覆盖

当前 Flutter 入口覆盖以下公开和受保护工作区：

- 公开首页、患者/医生/管理员登录与患者注册，以及健康工具中的半衰期、个体化剂量、
  利用率/回收率和多次注射计划计算器。
- 患者端：健康概览、活性与注射记录（新增/编辑/删除）、个人资料、医患留言、
  DICOM 批次上传/列表/删除，以及带健康提示的 AI 助手。
- 医生端：今日概览、患者档案和注射记录筛选、患者留言回复、医生个人资料查看。
- 管理员端：管理总览、患者和医生账号维护、留言查看/删除、系统日志查看。

患者、医生和管理员工作区均按会话 `role` 做路由守卫；角色不匹配时不会仅凭前端
导航进入另一个工作区，服务端 API 仍是最终授权边界。

### DICOM 兼容边界

Flutter 患者页负责 DICOM 批次的元数据列表、分页、上传和删除，并显示可用文件名。
现有的交互式医学影像浏览器尚未由 Flutter 重写；患者 Flutter 会话通过“旧版影像
浏览器”入口桥接到旧路径 `/医学影像浏览器/`。打开某个批次时，同批次入口会传递
`patient_id` 和 `batch_id` 作为查看范围选择器；它们不是凭据，不能用来替代服务端
授权，也不能把 token 拼到 viewer 或文件 URL 的查询参数中。顶部的旧 viewer 入口
仍用于不指定批次的旧页面/本地文件场景。

因此，涉及具体影像渲染、旧查看器兼容行为或旧页面专用参数时，仍以该旧 viewer 为
边界，不要把 `/flutter_web/` 的批次列表当成 viewer 替代品。影像下载/预览必须
继续经过受保护的 DICOM API。医生角色的 DICOM 后端授权尚未迁移到 Flutter，医生
工作区不提供可操作的 DICOM viewer 入口；不能从医生页面存在或患者端的桥接行为
推断医生可以查看或操作患者影像。

### 开发、构建与测试

在项目根执行发布脚本（脚本会从自身位置解析项目根，不依赖当前工作目录）：

```powershell
.\scripts\build-flutter.ps1
```

脚本在 `flutter_app/` 内按顺序运行 `flutter pub get`、`flutter analyze`、
`flutter test`（可用 `-SkipTests` 跳过测试）和
`flutter build web --release --base-href /flutter_web/ --no-wasm-dry-run
--no-web-resources-cdn`。其中 `--no-web-resources-cdn` 是生产发布的必选项，确保
CanvasKit、字体和其他 Web runtime 资源从 bundle 的同源路径加载。Flutter
始终先写默认的 `flutter_app/build/web`，脚本再将其安全同步到根目录
`flutter_web/`；不要使用会触发 Windows shader 写入问题的
`flutter build web --output ..\flutter_web`。同步前后只允许操作项目根下这个明确的
`flutter_web` 目录。

日常开发可以直接运行：

> 本机当前没有安装 Flutter SDK（`flutter`/`dart` 不在 PATH），因此仓库内的
> `flutter_web/` 是已验证的发布构建产物；改动 Flutter 源码后需要在装有 Flutter SDK
> 的环境执行 `scripts/build-flutter.ps1` 重新发布，Go 侧无需改动。

```powershell
Set-Location .\flutter_app
flutter pub get
flutter analyze
flutter test
flutter run -d chrome --web-port 8080
```

`API_BASE_URL` 仅用于 Flutter dev server 的开发联调，例如本机 Chrome 开发服务与
独立运行的 Go API 不同端口时。开发服务自己生成/提供的 CSP 与 Go 在生产环境托管
`/flutter_web/` 时返回的 CSP 是不同情境；开发期能跨源请求，不代表生产 bundle
可以跨源请求。生产构建不要设置跨域的 `API_BASE_URL`；不设置时，浏览器构建默认
使用当前页面来源，因此部署在 Go 服务下会访问同源 `/api/...`：

```powershell
flutter run -d chrome --dart-define=API_BASE_URL=http://127.0.0.1:8080
flutter build web --release --base-href /flutter_web/ --no-web-resources-cdn
```

Go 生产 Flutter handler 的 CSP 使用 `connect-src 'self'`，生产托管只支持 Flutter
页面、API 和 Web runtime 资源同源；生产构建必须使用
`--no-web-resources-cdn`，`CORS_ALLOWED_ORIGINS` 不会放宽这条 CSP，也不是跨域
生产的承诺。部署验收应检查 `flutter_bootstrap.js` 的 `_flutter.buildConfig` 含
`useLocalCanvasKit: true`，并确认 bundle 内存在本地 CanvasKit、
`assets/fonts/fallback/Roboto-Regular.ttf` 和
`assets/assets/fonts/NotoSansCJKsc-Regular.otf`。Noto 字体应为 16,437,364 bytes，
SHA-256 为 `2C76254F6FC379FDDFCE0A7E84FB5385BB135D3E399294F6EEB6680D0365B74B`。
loader 源码可能保留不可达的 CDN fallback
分支字符串，但本地 buildConfig 不得选择它；浏览器网络记录不得实际请求
`www.gstatic.com`、`fonts.gstatic.com` 等外部运行时 URL。
开发 server 跨源联调时，API 服务的 `CORS_ALLOWED_ORIGINS` 才需要逐项列出实际的
开发页面 origin（含 scheme、主机和端口），并且开发服务自身的 CSP/响应策略也必须
允许该连接；不要用 `*` 代替允许列表。预检请求、`Authorization` 请求头和实际
API 方法必须在 Go/CORS 配置中被允许。Flutter 的 `ApiClient` 会从会话统一发送
`Authorization: Bearer <token>`，登录请求除外；token 不放在 URL、hash 或普通页面
参数里。

### 路由与迁移/回滚

Flutter Web 保持默认 hash 路由。部署在子目录时，典型地址为
`/flutter_web/#/auth/patient/login`、`/flutter_web/#/patient`、
`/flutter_web/#/doctor`、`/flutter_web/#/admin` 和
`/flutter_web/#/calculators`；hash 后的路由由浏览器交给 Flutter，Go 只需要提供
`/flutter_web/` 及其白名单资源。直接访问 `/flutter_web` 会规范化到带尾斜杠的入口。

迁移时先运行 `go test ./...` 和 Flutter 的 `flutter analyze`/`flutter test`，再访问
`/flutter_web/` 验证登录、Bearer API 调用、角色守卫、计算器和患者/医生/管理员工作区；
同时保留 `/` 和所有旧 PHP 兼容 API，按业务链接逐步引导用户进入新入口。若新 bundle
或 API 联调出现问题，回滚入口只需停止引导到 `/flutter_web/` 并恢复到 `/`；旧页面、
旧 API 和旧 DICOM viewer 不依赖 Flutter 产物。需要恢复 Flutter 入口时，部署上一份
已验证的 `flutter_web/` release bundle，再重新执行同样的 smoke/test 检查。任何回滚
都不得把 `build/web`、symbols、maps 或临时文件直接公开。

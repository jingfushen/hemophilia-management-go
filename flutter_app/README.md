# 血友病综合医疗服务 Flutter Web

`flutter_app` 是旧 PHP 页面对应的 Flutter Web 客户端。它只依赖 Flutter SDK 与
`package:http`，接口继续使用项目根目录的 Go/PHP 兼容 API。

## 中文字体

项目将 `NotoSansCJKsc-Regular.otf` 作为本地 Flutter asset 注册为
`NotoSansCJKsc`，用于避免浏览器回退到缺少中文字形的字体或请求
`fonts.gstatic.com`。字体来自官方 [notofonts/noto-cjk](https://github.com/notofonts/noto-cjk)
仓库的 [SimplifiedChinese/NotoSansCJKsc-Regular.otf](https://raw.githubusercontent.com/notofonts/noto-cjk/main/Sans/OTF/SimplifiedChinese/NotoSansCJKsc-Regular.otf)，
随项目附带的许可证副本为 [Noto CJK Sans LICENSE](https://raw.githubusercontent.com/notofonts/noto-cjk/main/Sans/LICENSE)，
采用 SIL Open Font License 1.1。字体文件和许可证均存放在
`assets/fonts/`，生产环境不依赖在线字体；这也符合 Go self-only CSP 的同源资源要求。

已提交字体文件校验信息：`NotoSansCJKsc-Regular.otf` 为 **16,437,364 bytes**，
SHA-256 为
`2C76254F6FC379FDDFCE0A7E84FB5385BB135D3E399294F6EEB6680D0365B74B`。

## 本地运行

在已安装 Flutter SDK 的机器上执行：

```bash
cd D:/project-start/血友病管理系统/flutter_app
flutter pub get
flutter run -d chrome --web-port 8080
```

开发时若 Flutter dev server 与 Go API 不在同一来源，可以通过环境变量指定 Go
服务的绝对 API 根地址；此时 Go 服务需要正确配置 CORS：

```bash
flutter run -d chrome --dart-define=API_BASE_URL=http://localhost:8080
```

`API_BASE_URL` 仅用于 Flutter dev server 调用 Go+CORS 开发环境。生产部署应让
Flutter 静态资源与 Go API 使用同一来源，CSP 的 `connect-src` 至少包含 `'self'`，
不要把生产 API 地址硬编码到 `API_BASE_URL`。

## 构建与部署

```bash
flutter build web --release --no-web-resources-cdn
```

生产构建必须关闭 Flutter 的 gstatic CanvasKit/Roboto CDN，使用同源资源，才能
满足 Go 托管环境的 self-only CSP（尤其是 `connect-src 'self'`）要求。

部署在 `/flutter_web/` 子目录时，请保留 `web/index.html` 中的
`<base href="$FLUTTER_BASE_HREF">`，并使用 Flutter 构建参数生成正确的 base href：

```bash
flutter build web --release --base-href /flutter_web/ --no-web-resources-cdn
```

Flutter Web 当前使用 hash 路由（例如 `/#/auth/patient/login`）。服务器只需提供
静态资源入口，不应依赖普通路径的 history fallback。API 请求仍然发送到来源根目录下的 `/api/...` 及
`/管理员/api/admin.php?action=...`。

## 路由

应用只支持 Flutter Web 默认的 hash URL（例如 `/#/auth/patient/login`）。受保护页面会检查本地会话中的
`role`，患者、医生和管理员之间不会互相越权。

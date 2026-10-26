# 血友病患者服务小程序

## 项目结构

```
小程序/
├── app.js              # 小程序入口文件
├── app.json            # 小程序配置
├── app.wxss            # 全局样式
├── project.config.json # 项目配置
├── sitemap.json        # 站点地图
├── pages/
│   ├── index/          # 首页（登录+菜单）
│   │   ├── index.js
│   │   ├── index.json
│   │   ├── index.wxml
│   │   └── index.wxss
│   └── webview/        # WebView页面
│       ├── webview.js
│       ├── webview.json
│       ├── webview.wxml
│       └── webview.wxss
└── assets/
    └── icons/          # 图标资源
```

## 部署步骤

### 1. 准备工作

1. **注册微信小程序**
   - 访问 [微信公众平台](https://mp.weixin.qq.com/)
   - 注册小程序账号，获取 AppID

2. **下载微信开发者工具**
   - 访问 [微信开发者工具下载页面](https://developers.weixin.qq.com/miniprogram/dev/devtools/download.html)
   - 下载并安装对应系统版本

### 2. 配置业务域名（重要）

WebView 嵌入方式必须配置业务域名：

1. 登录微信公众平台 → 开发管理 → 开发设置 → 业务域名
2. 添加您的服务器域名（如 `https://your-domain.com`）
3. 下载校验文件放到服务器根目录
4. 点击保存

**注意**：
- 域名必须支持 HTTPS
- 开发阶段可在开发者工具中勾选「不校验合法域名」进行调试

### 3. 修改配置

1. 打开 `project.config.json`，将 `appid` 改为您的小程序 AppID
2. 打开 `app.js`，修改 `baseUrl` 为您的服务器地址：
   ```javascript
   globalData: {
     baseUrl: 'https://your-domain.com'
   }
   ```

### 4. 准备图标资源

在 `assets/icons/` 目录下放置以下图标（建议尺寸 81x81 像素）：
- `home.png` - 首页图标
- `home-active.png` - 首页选中图标
- `message.png` - 留言图标
- `message-active.png` - 留言选中图标
- `logo.png` - Logo 图标
- `avatar.png` - 默认头像

### 5. 导入并调试

1. 打开微信开发者工具
2. 选择「导入项目」
3. 选择 `小程序` 目录
4. 填写 AppID
5. 点击「导入」

### 6. 上传发布

1. 在开发者工具中点击「上传」
2. 填写版本号和说明
3. 登录微信公众平台提交审核
4. 审核通过后发布

## H5 页面适配说明

为使 H5 页面在小程序 WebView 中正常工作，需要在 H5 页面中添加以下代码：

### 1. 引入 JSSDK

```html
<script src="https://res.wx.qq.com/open/js/jweixin-1.6.0.js"></script>
```

### 2. 与小程序通信

```javascript
// 向小程序发送消息
wx.miniProgram.postMessage({
  data: {
    action: 'login',
    patientId: '123',
    token: 'xxx'
  }
})

// 返回小程序上一页
wx.miniProgram.navigateBack()
```

### 3. 判断是否在小程序环境

```javascript
function isInMiniProgram() {
  return window.__wxjs_environment === 'miniprogram'
}
```

## 功能限制

WebView 方式有以下限制：

1. **DICOM 影像查看** - 可能需要使用小程序原生组件
2. **文件上传** - 部分功能可能受限
3. **支付功能** - 需要使用小程序原生支付

## 测试清单

- [ ] 登录功能正常
- [ ] 留言发送/撤回正常
- [ ] 图片上传正常
- [ ] 个人信息显示正常
- [ ] 注射记录显示正常
- [ ] 半衰期计算器正常
- [ ] AI 助手正常

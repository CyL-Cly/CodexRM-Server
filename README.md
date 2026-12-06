# CodexRM Server

中继、配对和认证、Web/PWA、Linux Server 更新器及 STUN 服务。`protocol/`、`p2p/`、`securechannel/`、`release/` 和 `updater/` 是 Agent 与 Android 共用的 Go 包；`server/` 也供 Agent 本机中继使用。Server 不依赖另外两个仓库。

## 开发

```sh
go test ./...
node --test web/*.test.mjs
bash build/scripts/test-install-server.sh  # Linux

go run ./cmd/codexrm-server --addr 127.0.0.1:8080 --web ./web
```

Web 从 `web/` 提供，不需要 npm 构建。工作区沿用 Android 端的深浅配色、三段式磨砂顶栏、聊天气泡和胶囊输入区；桌面保留可拖动的侧栏，窄屏的设备切换和主题设置收在顶栏 `⋮` 中。可选的 HiUI 状态页见[开发说明](https://github.com/CyL-Cly/CodexRM#hiui-服务状态页)。Linux 安装脚本在 `build/scripts/install-server.sh`，systemd、Nginx 和 STUN 配置在 `deploy/`。正式更新前在 `release/server.go` 递增 Server 版本号和版本码，并在主仓库更新版本锁定。

网页/PWA 的前端更新由用户点击确认。对话生成中也可以更新，更新后会重连并尝试打开原会话，保留文本草稿；只有消息正在发送、尚未确认时需要稍等。这不会重启电脑 Agent。

**本仓库不发布 GitHub Releases**。安装包和更新统一从 [CodexRM 主仓库](https://github.com/CyL-Cly/CodexRM) 构建与发布，拆分前的提交历史也保留在主仓库。

# 贡献指南

InkPerch 目前聚焦在一台 Mac + 一台阅星曈 X4 Classic 的本地协作场景：墨水屏负责看状态，所有授权、回复和会话控制都留在电脑上完成，暂时不打算引入云端服务或常驻后台守护进程。

## 本地开发

1. 装好 Go、Node.js 和 [mise.toml](mise.toml) 里的 Lua 工具链（`mise install`）。改完代码顺手跑下格式化：Go 用 `gofmt`，Lua 用 `make fmt-device`，前端用 `web/node_modules/.bin/prettier --write`。
2. 改了 BLE 协议或快照结构时，记得同步更新 [PROTOCOL.md](PROTOCOL.md)、Go 发送端、Lua 接收端以及 `TestLuaInterop`。
3. 提交前跑一遍 `mise exec -- make check`；只动了设备端的话，至少跑一下 `mise exec -- make lint-device test-device`。
4. 改了墨水屏界面布局的话，可以用 `make xtapp-preview` 生成预览目录，在 Studio 的 `x4_classic` 模拟器里过一遍长项目名、反黑置顶、翻页、空列表和断连提示。

## 提 Issue 与 PR

- 提 Bug 时麻烦带上系统版本、复现步骤以及 `make check-magpie` 的结果（如果涉及 Magpie）；注意别把含真实项目路径或会话正文的原始 JSON 直接贴到公开 Issue 里。
- 一个 PR 尽量只解决一件事，简单说明改了什么行为、跑过哪些测试就行；不要把 `build/`、`dist/`、本机工具配置或真实会话截图带进提交里。
- 仓库目前还没有选定开源许可证，引入第三方代码或图片素材时请留意版权归属。

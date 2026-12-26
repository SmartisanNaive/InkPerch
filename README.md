<p align="center">
  <img src="xtapp/store/icon.png" width="88" alt="InkPerch 图标">
</p>

<h1 align="center">InkPerch</h1>

<p align="center">
  把多个 Claude Code 会话状态挂在 Mac 菜单栏，顺便把「待授权」和「待回复」的任务置顶送到桌面的阅星曈 X4 Classic 墨水屏上。
</p>

<p align="center">
  <a href="#快速开始mac-端">快速开始</a> ·
  <a href="#x4-classic-墨水屏端">X4 Classic 端</a> ·
  <a href="docs/magpie.md">Magpie 接入说明</a> ·
  <a href="PROTOCOL.md">BLE 协议</a> ·
  <a href="CONTRIBUTING.md">贡献指南</a>
</p>

<p align="center">
  <img src="docs/images/desk-setup.jpg" width="760" alt="放在桌面上的 MacBook 与阅星曈 X4 Classic 墨水屏看板">
</p>

写代码的时候经常同时开几个终端窗口跑 Claude Code，切去干别的事就容易忘了哪个窗口卡在权限确认或提问上。InkPerch 让手边那块墨水屏充当一块安静的副屏——只管看状态，真要授权、回复还是回到 Mac 上敲键盘。整套同步走低功耗蓝牙（BLE），不依赖 Wi-Fi、云端服务或后台常驻守护进程。

## 界面长什么样

<p align="center">
  <img src="docs/images/mac-panel.png" width="250" alt="Mac 菜单栏面板">
  <img src="docs/images/classic-overview.png" width="250" alt="X4 Classic 会话列表">
  <img src="docs/images/classic-detail.png" width="250" alt="X4 Classic 会话详情">
</p>

<p align="center"><sub>左：Mac 菜单栏面板 · 中 &amp; 右：X4 Classic 480×800 画面（示例会话）</sub></p>

- **「待授权」与「待回复」反黑置顶**：不管开了多少窗口，需要你拍板的那条永远排在最上面，后面依次是「失败」「运行中」「本轮结束」和「未知」。
- **单机也能直接用**：不连墨水屏、或者出门没带设备时，Mac 菜单栏上的面板和角标计数照常工作。

## 它是怎么串起来的

<p align="center">
  <img src="docs/images/workflow.jpg" width="720" alt="InkPerch 工作流：Mac 通过 BLE 同步到 X4 Classic">
</p>

- **Magpie 负责发现会话与额度**：调用本机 `magpie sessions --limit 100 --json` 筛选近 24 小时内的 Claude Code 与 Antigravity 会话，并定期读取 `magpie quota --json` 同步当前账号剩余额度与重置时间。
- **Hooks 补充实时状态**：支持 Claude Code（`••• → 一键启用`）以及 Antigravity（可通过仓库里的 `plugin/` 统一导入 Magpie 管理），区分 `运行中`、`待授权`、`待回复`、`本轮结束` 和 `失败`，关闭窗口自动隐藏。
- **BLE 只传最小摘要**：每次同步只发送短编号、项目简称/别名、Git 分支、状态、时间、任务短摘要和 Magpie 额度，不传代码、对话正文或完整路径（详见 [BLE 协议](PROTOCOL.md)）。

<p align="center">
  <img src="docs/images/states-strip.png" width="720" alt="X4 Classic 三种空/异常状态插画：等待连接、暂无活跃会话、已断开或数据源不可用">
</p>

<p align="center"><sub>设备内置的 1-bit 木刻风状态插画，断连时保留最后一帧画面并在顶栏标出上次同步时间</sub></p>

## 快速开始（Mac 端）

先确保本机装好了 [Magpie](https://github.com/yetone/magpie) 和 Claude Code；源码编译还需要 Xcode Command Line Tools、Go（见 `go.mod`）、Node.js / npm 和 Make。

```sh
go install github.com/egoist/mygo/cmd/mygo@v0.11.1
make build
open "dist/darwin-$(go env GOARCH)/InkPerch.app"
```

如果想把应用拖进「应用程序」长期使用，**先移动位置，再开启 Hooks**——因为 Claude Code Hook 配置里写入的是 `.app` 包内助手的绝对路径。之后直接从 Finder 或用 `open` 启动即可（直接执行包内二进制拿不到 macOS 蓝牙权限说明）。

### 接入 Magpie 与 Hooks

> 更细的步骤和常见路径问题可以看 [Magpie 接入说明](docs/magpie.md)。

1. **打开 Magpie 会话读取**：确保在 Magpie 的 Sessions 页面能看到本机 Claude Code 记录，或在根目录跑一下 `make check-magpie` 看看能读到几条会话。
2. **开启 Claude Code Hooks**：点开菜单栏图标右上角 `•••` → **Claude Code Hooks** → **一键启用**。应用会把带 `InkPerch:v1` 标记的异步命令合并进 `~/.claude/settings.json`（如果设置了 `CLAUDE_CONFIG_DIR` 则写入对应目录）。
3. **通过 Magpie 统一管理（含 Antigravity）**：仓库里的 [`plugin/`](plugin/) 目录同时包含 Claude Code（`.claude-plugin/plugin.json` + `hooks/hooks.json`）与 Antigravity（`plugin.json` + `hooks.json`）插件声明，可在 Magpie 的 **Library › Claude plugins** 中直接导入该目录统一开关（记得不要和面板内置的一键启用同时打开）。

如果同一个项目同时开了多个会话，面板会用不同的 `#短编号` 区分；嫌目录名太长或者不想在屏幕上暴露真实项目名，可以在 `•••` → **项目别名** 里改个简称。

<details>
<summary>面板上的几种常见状态说明 &amp; 数据路径</summary>

- **数据源不可用**：`magpie` 命令行调用失败或路径没找到。默认优先读取 `INKPERCH_MAGPIE` 环境变量，其次是 `/Applications/Magpie.app/Contents/MacOS/magpie` 和 `PATH` 中的 `magpie`。（注：不要手动给查询命令加 `--days`，部分版本的 Magpie 加了会返回用量统计而不是列表。）
- **未知**：能读到会话，但还没有收到过 Hook 事件；启用 Hooks 后再跑一轮新任务就会开始更新。
- **本机数据位置**：`~/.inkperch/settings.json` 存设备 ID 和项目别名，`~/.inkperch/events/` 按会话 ID 哈希缓存最近状态（超过 24 小时的记录会自动清理）。
- **卸载清理**：先在面板 `•••` 里点移除 Hooks，忘记设备并退出应用，再删除 `.app` 和 `~/.inkperch/`。

</details>

## X4 Classic 墨水屏端

> [!NOTE]
> 设备端声明 XTAPP API 2.25（用到了 BLE 和桌面组件）。按 InkApp 文档说明，API 2.x 应用需要设备刷入**甘草固件**才能安装运行；如果手头机器还是原厂固件，可以先用 Mac 面板或通过下面的 Studio 模拟器看效果。

### 在 InkApp Studio 里预览

Studio 模拟器本身不带蓝牙，正式工程在模拟器里会显示「蓝牙不可用」；如果想看带 7 条示例数据的交互效果，可以先生成一份模拟版预览工程：

```sh
make xtapp-preview
```

把生成的 `build/xtapp-preview/` 交给 `run_xtapp_preview`（设备选 `x4_classic`）即可看到效果。按**左键**可以轮流切换「正常看板 / 已断开 / 数据源不可用 / 空列表」四种画面。

### 打包与真机使用

如果设备环境支持 XTAPP API 2.25+ 和 BLE，可以直接通过 Studio 推送到设备，或者用官方打包脚本打成 `.xtapp`：

```sh
make xtapp PACKAGER=/你的路径/tools/lua_app_packager/pack.py
```

产物在 `dist/InkPerch.xtapp`。在设备上打开 InkPerch 并保持在前台，回到 Mac 面板点「扫描设备」连接即可（支持按服务 UUID 或设备名 `InkPerch` 发现，连上并收齐第一份快照后状态会变成「已连接」）。

- **按键操作**：`↑ / ↓` 选会话或翻页（从第 1 条继续按 `↑` 可选中顶部额度条），`OK` 看会话详情或全部额度，`返回` 回列表或退出，`右键` 开关「桌面常驻」（会额外耗电）。
- **锁屏与桌面组件**：支持对应能力的宿主上，`左键` 可设为默认锁屏，同时提供 `1×1`、`2×1`、`2×2` 三种桌面组件。锁屏和组件展示的是上次同步写入的摘要，熄屏休眠期间不会在后台继续连蓝牙。
- **断连表现**：蓝牙断开时屏幕会保留最后一帧画面，并在顶部标出「已断开」和上次同步时间；Mac 端在唤醒或意外断连后会自动重连。

## 开发与测试

Lua 工具链版本写在 [mise.toml](mise.toml) 里（Lua 5.5.1、LuaLS 3.19.4、StyLua 2.7.0），Go 和 Node.js 按平时习惯装好就行。

```sh
# 安装前端依赖与 Lua 工具链
npm ci --prefix web --ignore-scripts --no-audit --no-fund
mise install

# 运行全套检查（Lua lint/测试 + Go race 测试 + Go→Lua 分包互通测试 + 前端构建）
mise exec -- make check
```

<details>
<summary>常用 Make 目标 &amp; 仓库目录一览</summary>

| 命令 | 说明 |
| --- | --- |
| `make build` | 编译前端、Hook 助手并打包 `InkPerch.app` |
| `make dev` | 启动 MyGo 开发模式 |
| `make check-magpie` | 检查本机 Magpie 可读到的 Claude Code 会话数 |
| `make lint-device` | Lua 语法、StyLua 格式和 LuaLS 静态检查 |
| `make fmt-device` | 按 [.stylua.toml](.stylua.toml) 格式化设备端 Lua 代码 |
| `make test-device` | 使用模拟宿主测试列表、锁屏和组件逻辑 |
| `make test-go` | `go test -race`、`go vet` 与 Go → Lua 分片解析互通测试 |
| `make xtapp-preview` | 生成 Studio 预览目录 `build/xtapp-preview/` |

```text
.
├── main.go / app.go      # Mac 菜单栏入口、托盘与状态轮询
├── web/                  # React + TypeScript 菜单栏面板界面
├── cmd/
│   ├── hook/             # Claude Code Hook 短时上报助手
│   └── check-magpie/     # Magpie 数据源检查小工具
├── internal/
│   ├── board/            # Magpie 读取、Hook 状态归并、本地配置存储
│   ├── link/             # 快照队列、BLE 分片协议与重连逻辑
│   └── nativeble/        # TinyGo Bluetooth 适配层
└── xtapp/
    ├── app/              # X4 Classic 正式源码（列表、详情、锁屏、组件、资源）
    ├── preview.*         # Studio 预览构建与模拟桥接
    └── *test.lua         # 设备端与分片协议本地测试
└── plugin/               # 供 Magpie / Antigravity 导入的统一 Hook 插件包
```

</details>

## 参与贡献 & 其它

欢迎提 Issue 或 PR，改动前可以先看一眼 [贡献指南](CONTRIBUTING.md)。

相关参考：[Claude Code Hooks](https://code.claude.com/docs/en/hooks) · [Magpie](https://github.com/yetone/magpie) · [MyGo](https://github.com/egoist/mygo) · [TinyGo Bluetooth](https://github.com/tinygo-org/bluetooth) · [InkApp 文档](https://inkapp.xteink.cn/docs/v2-spec-31)

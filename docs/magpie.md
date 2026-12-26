# 在 Mac 上接入 Magpie 与 Claude Code

[返回 README](../README.md) · [Magpie](https://github.com/yetone/magpie) · [Claude Code Hooks](https://code.claude.com/docs/en/hooks)

这一步只需要把 Mac 面板跑通，不用连墨水屏，也不用改动模型、API Key 或网关设置。下面命令基于 macOS 版 Magpie **0.1.7217**。

| 配置项 | 作用 | 没配好的表现 |
| --- | --- | --- |
| Magpie 会话读取权限 | 让 InkPerch 拿到会话 ID、项目目录和活跃时间 | `magpie` 能运行，但列表是空的 |
| InkPerch → Claude Code Hooks | 补充「运行中 / 待授权 / 待回复 / 结束」状态 | 项目能列出来，但状态一直是「未知」 |
| macOS 蓝牙权限 | 连接 X4 Classic 墨水屏 | 不影响 Mac 本机面板正常看状态 |

## 1. 确认 Magpie CLI

从 [Magpie Releases](https://github.com/yetone/magpie/releases) 下载安装并打开一次。即使终端里没有全局 `magpie` 命令，也可以直接调用应用包里的可执行文件：

```sh
MAGPIE=/Applications/Magpie.app/Contents/MacOS/magpie
"$MAGPIE" --version
```

## 2. 开启 Claude Code 会话读取

打开 Magpie 的 **Sessions（会话）** 页面，如果已经能看到本机 Claude Code 记录就可以跳过这一步。（如果界面里找不到 Sessions，检查一下 **Settings → General** 是否开了仅 **Gateway** 模式。）

也可以直接用命令行只对 Claude Code 开启读取权限（不需要开 `all`）：

```sh
"$MAGPIE" sessions read on claude
```

## 3. 检查 InkPerch 能否读到会话

先在任意本地项目跑一轮 Claude Code，然后回到 InkPerch 仓库根目录运行：

```sh
make check-magpie
```

正常会看到类似输出：

```text
Magpie 可用，符合看板条件的 Claude Code 会话：1
```

InkPerch 内部调用的是 `sessions --limit 100 --json`，然后筛出近 24 小时内的 `claude` 会话。注意不要自己加 `--days 1`，该版本的 Magpie 会改返回用量汇总而不是会话列表。

### Magpie 不在 `/Applications` 里怎么办

InkPerch 按 `INKPERCH_MAGPIE` → `/Applications/Magpie.app/Contents/MacOS/magpie` → `PATH` 的顺序查找可执行文件。从 Finder 打开的应用不一定继承终端的 `PATH`，如果装在别的位置，可以用环境变量指定后启动：

```sh
INKPERCH_MAGPIE="$MAGPIE" make check-magpie
open --env "INKPERCH_MAGPIE=$MAGPIE" "dist/darwin-$(go env GOARCH)/InkPerch.app"
```

## 4. 打开实时状态（Hooks）

1. 先把 `InkPerch.app` 放到准备长期使用的位置（例如 `/Applications`），再打开它。
2. 点菜单栏 InkPerch 图标 → **••• → Claude Code Hooks → 一键启用**。应用会自动把 `InkPerch:v1` 的 Hook 命令合并进 `~/.claude/settings.json`。
3. 在 Claude Code 中输入 `/hooks`，确认 `UserPromptSubmit`、`PreToolUse`、`Stop` 等钩子里出现了 `inkperch-hook`。之前已经开着的旧会话如果没加载新配置，重启一下会话即可。
4. 再在 Claude Code 里发一轮任务，就能在面板上看到状态从「运行中」变成「本轮结束」，或者在弹出工具确认时看到「待授权」置顶。

> 如果平时通过 `CLAUDE_CONFIG_DIR` 使用自定义 Claude Code 配置目录，启动应用时带上同一变量即可，例如 `open --env "CLAUDE_CONFIG_DIR=$CLAUDE_CONFIG_DIR" /Applications/InkPerch.app`。

### 通过 Magpie 插件统一管理（Claude Code + Antigravity）

仓库的 [`plugin/`](../plugin/) 目录同时提供了 Antigravity（`plugin.json` + `hooks.json`）和 Claude Code（`.claude-plugin/plugin.json` + `hooks/hooks.json`）插件定义，Hook 命令默认指向 `/Applications/InkPerch.app/Contents/Resources/inkperch-hook`。

如果想在 Magpie 的 **Library › Claude plugins** 里统一开关，可以直接导入该目录（记得先在 InkPerch 面板里移除内置 Hook，避免重复上报）：

```sh
magpie library plugin import /你的路径/InkPerch/plugin
```

如果 Magpie 中只分发了 Claude Code 而未启用 Antigravity，也可以直接用 Antigravity 安装同一个目录：`agy plugin install /你的路径/InkPerch/plugin`。

## 5. 常见问题排查

| 现象 | 怎么看 |
| --- | --- |
| 数据源不可用 | 先跑 `"$MAGPIE" --version` 和 `make check-magpie`，确认 CLI 路径正确且能正常返回 JSON。 |
| CLI 有结果，面板为空 | 确认两边用的是同一个 Magpie 路径和同一个 macOS 用户，等待最多 8 秒或点面板上的 `↻` 刷新。 |
| 项目一直显示「未知」 | 用 `/hooks` 检查钩子有没有生效；如果移动过 `InkPerch.app` 的位置，在 `•••` 里先移除再重新启用 Hooks。 |
| 同一项目出现好几条 | 正常现象，看板是按会话区分的，可以用 `#短编号` 对应具体终端。 |
| 墨水屏显示「已断开」 | 和 Magpie 无关，先确认 Mac 面板本身是否正常，再检查系统蓝牙权限和设备端是否打开了 InkPerch。 |

## 6. 取消集成

在 InkPerch 面板 **••• → Claude Code Hooks → 移除** 即可清理掉写入 `~/.claude/settings.json` 的钩子（直接退出应用不会自动移除 Hooks）。如果想一并关掉 Magpie 的 Claude Code 会话读取权限，可以单独跑一句：

```sh
"$MAGPIE" sessions read off claude
```

# cloudy-dev MCP

让 Claude Code、Codex 直接操作 Cloudy：读页面和控件、点按钮、输入、放歌、截图，也能跑源码回归。默认操作的是你自己正在用的 Cloudy，沿用各音乐源当前的登录状态。窗口藏在托盘里或最小化时同样能用，而且不会动你的鼠标和键盘。

## 工作方式

AI 控制是隐性的，设置里没有开关。Cloudy 一启动就在 `%TEMP%\cloudy-automation.sock` 上监听，只有你的 Windows 账户能连上。放在临时目录，是因为这台电脑上 AppData 里其他目录的 Unix 套接字会报“参数无效”，框架的单实例锁也放在临时目录。

MCP 服务器 `cloudy-dev-mcp.exe` 连到这个套接字，把下面这些工具提供给 AI。

| 工具 | 作用 |
| --- | --- |
| `app_state` | 当前页面、登录账号、正在播放、播放队列、各窗口是否可见或最小化 |
| `app_action` | 执行 Cloudy 自己提供的命令：跳转页面、打开设置或正在播放、听歌识曲弹窗、播放、暂停、切歌、跳转进度、调音量、迷你窗口、桌面歌词、显示或隐藏窗口等。完整清单和每个命令的参数、副作用由 Cloudy 在连接时报给 MCP，`app_session` 的 `status` 里 `app.actions` 能看到 |
| `ui_inspect` | 读取窗口里的控件：编号、角色、文字、位置、可用动作 |
| `ui_input` | 点击、双击、右键、移动、拖动、滚动、按键、输入文字，执行控件动作，或模拟触屏手指（轻点、长按、滑动） |
| `ui_capture` | 把窗口画面保存成 PNG，也可以直接返回图片 |
| `app_session` | 连接、启动或断开 Cloudy（见下） |
| `workspace_info`、`run_checks`、`capture_scene` | 核对工作树，跑歌词或正在播放回归，生成固定场景截图 |

其他工具在没有会话时会自己去连你的 Cloudy。`app_session` 用来决定连哪一个：

- `{"action":"start"}`：连你的 Cloudy。它没在运行就先启动已安装的版本，加 `"background":true` 时启动后直接藏在托盘里。
- `{"action":"start","source":"worktree"}`：Cloudy 没在运行时，按配置的工作树构建一份，用你的数据和登录启动。版本号会比工作树高一个补丁号并带 `-dev`，所以不会弹更新。
- `{"action":"start","profile":"isolated"}`：按工作树构建一份隔离的、未登录的 Cloudy，和你的 Cloudy 同时运行，MCP 退出时一起退出。之后工具不会再自动改连你的 Cloudy，测试动作不会落到你的账号上。它默认藏在托盘里（托盘图标照常显示）并且静音，加 `"visible":true` 显示窗口，加 `"audible":true` 出声。

## 音乐源和实体引用

Cloudy 和 MCP 服务器之间使用自动化协议 5。每条连接的首包是 `{"action":"hello","protocol":5}`。版本不一致时立即断开，按提示更新并重启对应程序。MCP 客户端的 `initialize.protocolVersion` 保持不变。

`app_session` 的 `start` 和已连接时的 `status` 都返回 `protocol` 和 `app`。启用或停用插件后，用 `status` 重新握手。查看 `app.sources` 中每个源的 `id`、`name`、`capabilities`、`extensions` 和 `pages`。全局命令省略 `sources`，限定来源的命令在 `app.actions[].sources` 列出可用源，没有可用源时隐藏。页面总表见 `app.pages`。

实体引用 `{source,id}` 由两个字符串组成，直接写在请求里。例如，若 `demo` 支持搜索和播放，可先发 `{"action":"search","source":"demo","query":"海阔天空"}`，再将 `search_results` 中选中项的两个字段原样传回，如 `{"action":"play_song","source":"demo","id":"0007:曲"}`。数字类型的 `id` 会被拒绝。播放后轮询 `app_state` 查看 `ready` 和 `playback_error`。

## 当前曲目的歌词

在 `app.actions` 中检查是否有 `get_lyrics`。有当前曲目时，`app_state` 只返回 `lyrics_info` 摘要。等 `status` 为 `ready`，再通过 `app_action` 读取整首歌词。例如 `{"action":"get_lyrics","source":"demo","id":"0007:曲"}`。从 `track` 原样复制 `source` 和 `id`，播客单集还要传 `"args":{"episode_id":"单集 ID"}`。如果已切歌，命令会返回 `stale_target:`，此时重新读取状态即可。

直接连接套接字时，先按协议 5 握手，再发 `{"action":"state"}` 读取 `state.track` 和 `state.lyrics_info`。上述 `get_lyrics` 请求返回的正文位于 `state.lyrics.lines`。MCP 的 `app_state` 和 `app_action` 已经取出了 `state` 这一层。

- `lyrics_info.status` 分为 `loading`（加载中）、`ready`（可读）、`instrumental`（明确标为纯音乐）、`none`（没有歌词）和 `failed`（加载失败）。仅 `get_lyrics` 返回 `lyrics.lines`，未就绪时是空数组。它只读播放器已有的数据，不请求音乐源，不打开窗口，也不改变播放状态。
- 按当前连接、曲目标识和 `lyrics_info.revision` 缓存歌词。逐字补全、替换自选歌词等会改变版本号，读取后以同一份响应里的版本号为准。`has_word_timing`、`has_translation`、`has_romanization` 表示是否包含逐字时间、翻译和罗马音。
- 行的 `text` 是原文，`translation` 和 `roman` 有值时才返回。只有带真实逐字时间的行才有 `timed: true` 和 `words`。行和字的 `start_ms`、`end_ms` 都从曲目开头起算。纯文本歌词有 `lyrics.plain: true`，行时间为 0，按原顺序展示。
- 用 `position_ms + lyrics_info.offset_ms` 对照时间戳。正偏移让歌词提前显示，偏移可以单独变化，无需重新读取整首歌词。

## 喜欢和播放模式

`app_state` 返回当前曲目的 `can_like`（能否操作）、`liked`（是否喜欢）和播放器的 `play_mode`。以下请求都发给 `app_action`，窗口最小化或隐藏到托盘时也能用。

- `{"action":"set_liked","source":"demo","id":"9007199254740993","enabled":true}` 将当前曲目标为喜欢，传 `false` 取消喜欢。从 `app_state.track` 原样复制 `source` 和 `id`，播客单集还要将 `episode_id` 原样传给 `args.episode_id`。切歌后引用不符会拒绝请求。
- `{"action":"set_play_mode","args":{"mode":"shuffle"}}` 设置播放模式，支持 `order`（顺序播放）、`loop`（列表循环）、`one`（单曲循环）和 `shuffle`（随机播放）。

重复设置同一值不会反转状态。喜欢操作会修改对应音乐源的登录账号。客户端立即更新红心，音乐源拒绝时会恢复原状，面板可通过 `app_state` 刷新显示。

## 静默操作

- 输入不动你的鼠标和键盘，窗口藏在托盘里或最小化时也能读、能点、能截图。
- `show`、`restore` 默认只显示窗口，不抢焦点，也不挡在你正在用的窗口前面。加 `"focus":true` 才会激活窗口。
- 这些操作会影响窗口以外的地方：放歌会出声，用在你的 Cloudy 上还会改播放队列和听歌记录；迷你窗口和桌面歌词会出现在桌面上；菜单里的「复制」会写剪贴板；「打开文件夹」会打开资源管理器。MCP 的说明要求 AI 在你的 Cloudy 上只有你要求时才放歌或改账号内容，并在操作前说明会有哪些影响。

## 注意

- 指针输入分批送达，按下、每段移动和松开之间隔约两帧，和真人操作一样，进度条这类控件才能正常响应。
- `tap`、`long_press`、`swipe` 模拟触屏上的一根手指，走的是窗口真实的触屏手势：滑动会滚动手指下面的内容，落在进度条、音量条、标题栏这类按住拖动的地方时则和鼠标一样拖动；轻点算单击，长按算右键。
- 「正在播放」静止 3 秒后会进入安静模式（`app_state.now_playing_calm`），这时第一次按下只负责唤醒。先移动两次指针，等控件坐标稳定后再点或拖。
- 打开「正在播放」时，底部播放栏和面板里会短暂各有一根「播放进度」，等只剩一根再操作。
- 窗口在后台时，每次输入后会补画一帧，动画按真实时间推进。
- 窗口在后台时没有显示器要帧，动画只在读控件、输入、截图时各推进一帧。关掉「正在播放」这类会收起的面板后，先反复 `ui_inspect` 到它的控件消失，再去点它下面的东西，否则会点在还没收完的面板上。
- AI 的操作不会把窗口带到前台，也不会抢键盘：打开设置、从迷你模式回到主窗口、模拟手指轻点，窗口都待在原处，回到主窗口时它显示在你正在用的窗口后面。AI 切换迷你模式时不放变形动画。要把窗口拿到前面，用 `app_action` 的 `show` 或 `restore`，加 `focus`。
- MCP 调用的 go、git、tasklist 都不开控制台窗口。
- 截图是 CPU 重画的最后一帧。已经上传到显卡、内存里不再保留的图片会画成透明。

## 命令清单来自应用

Cloudy 有哪些命令、能打开哪些页面，都写在应用里（`internal/app/automation_actions.go` 的 `automationActions` 和 `automation.go` 的 `automationPages`），连接时随 `hello` 报给 MCP。同一协议版本下，应用新增命令或页面时，原有 MCP 照样能用，不用重新构建。新命令需要的新参数放在 `app_action` 的 `args` 里，MCP 原样转给应用。`automationProtocol` 只在旧版本会读错的改动时才加一。

## 安装和注册

只有 `mcp/` 本身改了才需要重新安装。下面这条命令一次完成构建、安装和验收（加 `--no-verify` 跳过验收）。正在运行的 MCP 会继续用旧程序，在 Claude Code 里用 `/mcp` 重连、重启 Codex 后才换成新的：

```powershell
node mcp/install.mjs
```

第一次注册：

```powershell
claude mcp add-json --scope user cloudy-dev '{"type":"stdio","command":"C:/Users/<你>/AppData/Local/cloudy-dev-mcp/cloudy-dev-mcp.exe","args":["-root","<Cloudy 工作树>","-go","<go.exe>","-gowork","<go.work 或 auto>","serve"]}'
```

Codex 在 `~/.codex/config.toml` 里加一段 `[mcp_servers.cloudy-dev]`，`command` 和 `args` 同上，`tool_timeout_sec = 900`（第一次构建工作树要几分钟）。

## 验收

```powershell
node mcp/verify-live.mjs
```

请在无插件和启用目标插件的环境下各跑一次。脚本逐项记录因离线或缺少能力跳过的检查，协议错误会使验收失败。脚本会启动一份隔离的 Cloudy，依次验证读控件、点击、中文输入、键盘、滚动、本地逐字歌词、切歌保护、播放、暂停、跳转、拖动进度条、音量、右键菜单、截图、迷你窗口、桌面歌词，以及窗口隐藏和最小化时的读取、点击和截图，最后关闭这份 Cloudy。用环境变量 `CLOUDY_GO` 和 `CLOUDY_GOWORK` 指定 Go 和工作区文件。

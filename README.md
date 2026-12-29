<div align="center">

<img src="docs/aidj/promo-hero.jpg" alt="Cloudy · 私人DJ" width="100%" />

<br />

<p>
  <img src="docs/aidj/icon-on.svg" alt="私人DJ开启图标" width="52" height="52" />
</p>

<h1>Cloudy · 私人DJ</h1>

<p>
  基于 <a href="https://github.com/nya-owo/cloudy">nya-owo/cloudy</a>（<b>1.5.5 插件化架构</b>）的个人自用分支，配合增强版网易云音源插件 <a href="https://github.com/Sarff11/cloudy-netease-aidj">Sarff11/cloudy-netease-aidj</a>，将网易云音乐移动端独占的官方 <b>私人DJ（豆花 / <code>F793-C2</code> 原声）</b> 与 <b>36 个官方场景漫游 API</b> 完整带到桌面端全听歌场景。
</p>

<p>
  <a href="https://github.com/Sarff11/cloudy-aidj/releases/latest">
    <img src="https://img.shields.io/github/v/release/Sarff11/cloudy-aidj?style=flat-square&color=54D236&label=Cloudy%20Release" alt="Latest Release" />
  </a>
  <a href="https://github.com/Sarff11/cloudy-netease-aidj/releases/latest">
    <img src="https://img.shields.io/github/v/release/Sarff11/cloudy-netease-aidj?style=flat-square&color=3B82F6&label=Plugin%20netease-aidj" alt="Plugin Release" />
  </a>
  <a href="https://github.com/Sarff11/cloudy-aidj/actions/workflows/sync-upstream.yml">
    <img src="https://img.shields.io/github/actions/workflow/status/Sarff11/cloudy-aidj/sync-upstream.yml?style=flat-square&label=Upstream%20Sync" alt="Upstream Sync" />
  </a>
  <img src="https://img.shields.io/badge/%E9%9F%B3%E8%89%B2%E9%94%81%E5%AE%9A-%E8%B1%86%E8%8A%B1%20F793--C2-54D236?style=flat-square" alt="Douhua F793-C2" />
  <img src="https://img.shields.io/badge/%E5%AE%98%E6%96%B9%E5%9C%BA%E6%99%AF%E6%BC%AB%E6%B8%B8-36%20%E7%A7%8D%E6%A8%A1%E5%BC%8F-F04E63?style=flat-square" alt="36 Official Scene Modes" />
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/License-AGPL--3.0-blue?style=flat-square" alt="AGPL-3.0" />
  </a>
</p>

<p>
  <a href="#architecture">1.5.5 插件架构</a> ·
  <a href="#icons">私人DJ 图标</a> ·
  <a href="#modes">全模式与场景漫游</a> ·
  <a href="#mixing">前奏混音与设置</a> ·
  <a href="#privacy">隐私说明</a> ·
  <a href="#download">安装与构建</a>
</p>

</div>

> 本项目为个人自用魔改分支，与网易云音乐官方无关，音乐与语音版权归各权利人所有。原版 Cloudy 的完整基础功能与界面设计请查阅上游仓库 [nya-owo/cloudy](https://github.com/nya-owo/cloudy)。关于将通用伴听能力纳入上游官方的提案可见 [nya-owo/cloudy#689](https://github.com/nya-owo/cloudy/issues/689)。

---

<a id="architecture"></a>

## 1.5.5 本体 + 插件解耦架构

Cloudy `1.5.5` 起全面转向开源多源播放器架构，本项目也已完成完全解耦：

- **Cloudy 本体（本仓库）**：在 `internal/music` 与 `internal/plugin` 新增通用可选扩展 `cloudy.extensions.companion: 1`（`verify` + `intros`）与 `SCENE_RCMD:<subMode>` 透传；播放器负责前奏人声叠混与智能混音避让；UI 层提供响应式「私人DJ」开关、徽章与 36 个官方场景漫游入口。
- **网易云增强插件（[Sarff11/cloudy-netease-aidj](https://github.com/Sarff11/cloudy-netease-aidj)）**：使用独立插件 ID `netease-aidj`（不与上游官方插件冲突），完整封装网易云 Android EAPI 私人DJ 豆花音色核验、批量前奏解读拉取及 36 场景漫游接口。后续网易云协议调整只需更新插件包，无需重新编译 Cloudy 本体。

---

<a id="icons"></a>

## 私人DJ 图标与开关交互

采用与网易云移动端私人DJ 一致的**五道弧形声波**矢量设计，覆盖播放底栏、正在播放页、私人 FM 页与首页台历；开启后**不替换当前歌单**，下一首起立即生效：

<div align="center">

| 开启状态（私人DJ 激活） | 关闭状态（待机） |
| :---: | :---: |
| <img src="docs/aidj/icon-on.svg" alt="私人DJ开启" width="84" height="84" /> | <img src="docs/aidj/icon-off.svg" alt="私人DJ关闭" width="84" height="84" /> |
| 亮绿状态点（`#54D236`）常亮<br />前奏播放时显示可点击的 **「私人DJ 前奏解读中」** 徽章 | 右下角显示 **`DJ`** 字样<br />点击一键核验豆花音色并启用，再次点击平滑退出 |

</div>

<br />

<div align="center">
  <img src="docs/aidj/promo-demo.webp" alt="Cloudy · 私人DJ 开关切换与前奏实时叠加混音演示" width="100%" />
</div>

<br />

- **严格锁定「豆花 / `F793-C2`」原声**：开启前自动调用 `cloudy.companion.verify` 核验音色，仅播放官方豆花原声，绝不用其他音色或第三方 TTS 替代。
- **单首跳过不关总开关**：正在播放前奏解读时，点击绿色 **「私人DJ 前奏解读中」** 徽章（或拖动进度条），即可在 `0.25s` 内平滑淡出本首解读并恢复原曲全音量，同时保持私人DJ 开启。

---

<a id="modes"></a>

## 全模式覆盖与 36 官方场景漫游

<div align="center">
  <img src="docs/aidj/promo-modes.jpg" alt="全模式私人DJ · 覆盖每一种听歌场景" width="100%" />
</div>

<br />

- **全模式私人DJ**：不再局限于独立电台，全面覆盖 **私人 FM（推荐 / 熟悉 / 探索）**、**全部场景与风格漫游**、**心动模式** 以及 **普通歌单 / 我喜欢的音乐 / 每日推荐 / 专辑**。
- **智能批量预热，切歌零等待**：支持超过 8 首自动分片批量拉取，并对下一首、心动模式首播、切换随机播放、插播与队列重排自动预热音频到内存；冷起播同步等待上限控制在 `3s`，弱网不卡歌。
- **直连网易云官方场景漫游（`SCENE_RCMD`）**：登录账号后，「私人 FM」页内 36 个语种 / 心情 / 场景 / 曲风直连网易云官方个性化接口，并全部支持叠加豆花解读；未登录或组合筛选自动平滑回退歌单漫游。

<details>
<summary><b>展开查看全部 36 个已验证的网易云官方 <code>SCENE_RCMD</code> 场景漫游模式</b></summary>

<br />

| 分组 | 支持的官方场景 / 心情 / 曲风 / 语种 |
| :--- | :--- |
| **语种（6）** | 华语（`CHINESE`）、欧美（`ENGLISH`）、粤语（`YUEYU`）、日语（`JAPANESE`）、K-Pop（`K_POP`）、全球（`GLOBAL`） |
| **心情（8）** | 伤感（`NIGHT_EMO`）、放松（`RELAX`）、欢快（`CHEERFUL`）、抒情（`LYRICAL`）、治愈（`CURE`）、情歌（`ROMANTIC`）、励志（`INSPIRATIONAL`）、经典（`JINGDIAN`） |
| **场景（9）** | 运动（`EXERCISE`）、助眠（`SLEEP_HELP`）、专注（`FOCUS`）、下雨天（`RAINY`）、打游戏（`GAMES`）、出行（`COMMUTE`）、咖啡馆（`COFFEE_SHOP`）、舞蹈（`DANCE`）、影视（`YINGSHI`） |
| **曲风（13）** | R&B（`RHYTHM_BLUES`）、说唱（`RAP`）、电音（`ELECTRONIC`）、摇滚（`ROCK`）、民谣（`FOLK`）、国风（`GUOFENG`）、轻音乐（`LIGHT`）、爵士（`JAZZ`）、蓝调（`BLUE`）、二次元（`ACG`）、拉丁（`LATIN`）、乡村乐（`COUNTRY`）、音乐剧（`MUSICAL`） |

</details>

---

<a id="mixing"></a>

## 前奏实时叠加混音与稳定性设置

<div align="center">
  <img src="docs/aidj/promo-intro-mix.svg" alt="音乐前奏实时叠加混音 · 声学包络架构" width="100%" />
</div>

<br />

- **多段原声连播 + 可调人声压低力度**：支持多段豆花语音（如历史听歌记忆 + 乐评点评）以 `120ms` 自然换气无缝拼接；原曲前 `0.12s` 自然起声后经 `0.23s` 余弦平滑压低至伴奏层，解读结束后 `1.20s` 平滑回升，并可在 **设置 → 播放 → 私人DJ** 中通过滑块调节 **人声压低力度**（`0%–100%`，默认 `72%`）。
- **三档解读频率可调**：在 **设置 → 播放 → 私人DJ → 解读频率** 支持切换 **偶尔**（每 3 首最多解读 1 次）、**标准**（默认批量获取、命中即播）与 **高频**（逐首独立请求以减少官方批处理频控，尽量每首都解读）。
- **智能混音 / 淡入淡出全路径避让**：自然播完切歌与手动点击切歌均自动避让私人DJ 解读；歌曲临近结尾才开启私人DJ 时也会自动撤防已挂起的过渡效果，彻底消除串音与开口吃音。
- **接口异常静默降级与状态自检**：若网易云接口临时波动或协议变更，播放过程自动静默降级并在连续失败时进入指数退避（不弹窗打扰、不阻塞切歌）；可随时在 **设置 → 播放 → 私人DJ → 可用性状态** 查看当前状态与最近一次失败原因，并一键 **重新检测**。

---

<a id="privacy"></a>

## 隐私与数据说明

- **仅驻留内存，绝不落盘**：签名语音链接与解码后的 MP3 音频缓冲仅存于内存（`Track.DJIntro` 标注 `json:"-"`），绝不写入 `session.json`、听歌历史或本地歌曲/下载缓存，也不触发红心、评论或听歌打卡。
- **即时中断与清理**：退出登录、切换账号时立即中断当前解读并彻底清空内存缓存；进入「一起听」期间自动暂挂私人DJ、退出后自动恢复。
- **零第三方中转**：仅使用你本机已登录的网易云会话直连网易云官方接口及可信音频 CDN（`*.music.126.net` / `*.music.163.com`），不经过任何第三方服务器，不收集或上传任何用户数据。

---

<a id="download"></a>

## 安装与本地构建

### 1. 安装本体与增强版网易云插件（设为主音源）

<div align="center">
  <img src="docs/aidj/install-steps.svg" alt="安装增强版网易云插件并设为主音源四步指南" width="100%" />
</div>

<br />

1. 前往 [Releases](https://github.com/Sarff11/cloudy-aidj/releases/latest) 下载并安装最新 Windows 版 Cloudy（软件内更新源与更新说明已独立指向本仓库）。
2. 启动后在「添加音源」页点击 **添加其他插件…**（或在 **设置 → 插件** 中安装），输入仓库名 **`Sarff11/cloudy-netease-aidj`** 在线安装（也可前往 [cloudy-netease-aidj Releases](https://github.com/Sarff11/cloudy-netease-aidj/releases/latest) 下载 ZIP 本地导入）。
3. 授权启用 **网易云音乐 · 私人DJ**（独立插件 ID `netease-aidj`，不与上游官方插件冲突），点击 **设为主平台** 并扫码或导入 Cookie 登录网易云账号。
4. 点击播放栏 / 正在播放页 / 私人 FM 页的 **私人DJ** 图标开启；如需调整 **解读频率**、**人声压低力度** 或检测接口状态，请前往 **设置 → 播放 → 私人DJ**。

### 2. 本地构建与测试（环境要求：Go，版本见 `go.mod`）

```powershell
# 一键验证、构建并安装到本地（支持 CLOUDY_GO / CLOUDY_GOMODCACHE / CLOUDY_INSTALL_DIR 覆盖）
powershell -ExecutionPolicy Bypass -File scripts/sync-and-install.ps1

# 需要先同步上游稳定版时可加 -SyncUpstream
powershell -ExecutionPolicy Bypass -File scripts/sync-and-install.ps1 -SyncUpstream
```

手动运行测试：

```sh
go vet ./internal/... ./scripts/...
go test -count=1 ./internal/music ./internal/plugin ./internal/player
go test -count=1 ./internal/app -run 'TestAIDJ|TestRoam|TestPlugin|TestPlayerBar|TestMainSource|TestUpdateFeed|TestFeedOf|TestBoard|TestChannel|TestSettings'
```

- **云端自动同步**：[.github/workflows/sync-upstream.yml](.github/workflows/sync-upstream.yml) 每日检测上游新版本、保留本仓库更新源与文档、执行 `go vet` 与 `-race` 并发测试，并自动发布 Windows 安装包。
- **旧版备份**：迁移前的 1.5.2 单体版本已完整保留在 Git 标签 `v1.5.2`。

## 贡献者

- [OpenAI Codex](https://openai.com/codex/) 整理了[客户端插件开发指南](docs/plugins.zh-CN.md)和[私人 DJ 音源插件](https://github.com/Sarff11/cloudy-netease-aidj)的文档入口。

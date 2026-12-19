<div align="center">

<a href="docs/aidj/cloudy-aidj-promo.mp4">
  <img src="docs/aidj/promo-hero.jpg" alt="Cloudy · 私人DJ（点击观看 1080p 功能宣传片）" width="100%" />
</a>

<p>
  <a href="docs/aidj/cloudy-aidj-promo.mp4"><b>▶ 观看 / 下载 1080p 功能宣传片（47s · 液态玻璃版）</b></a> ·
  <a href="https://github.com/Sarff11/cloudy-aidj/releases/download/v1.5.2/cloudy-aidj-promo.mp4">Release 直链下载</a>
</p>

<br />

<p>
  <img src="docs/aidj/icon-on.svg" alt="私人DJ开启图标" width="52" height="52" />
</p>

<h1>Cloudy · 私人DJ</h1>

<p>
  基于 <a href="https://github.com/nya-owo/cloudy">nya-owo/cloudy</a> 的个人自用分支，将网易云音乐移动端独占的官方 <b>私人DJ（豆花 / <code>F793-C2</code> 原声）</b> 与 <b>36 个官方场景漫游 API</b> 完整带到桌面端全听歌场景。
</p>

<p>
  <a href="https://github.com/Sarff11/cloudy-aidj/releases/latest">
    <img src="https://img.shields.io/github/v/release/Sarff11/cloudy-aidj?style=flat-square&color=54D236&label=Release" alt="Latest Release" />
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
  <a href="docs/aidj/cloudy-aidj-promo.mp4">功能宣传片</a> ·
  <a href="#icons">私人DJ 图标</a> ·
  <a href="#modes">全模式与场景漫游</a> ·
  <a href="#mixing">前奏混音原理</a> ·
  <a href="#download">下载与构建</a>
</p>

</div>

> 本项目为个人自用魔改分支，与网易云音乐官方无关，音乐与语音版权归各权利人所有。原版 Cloudy 的完整基础功能与界面设计请查阅上游仓库 [nya-owo/cloudy](https://github.com/nya-owo/cloudy)。

---

<a id="icons"></a>

## 私人DJ 图标与开关交互

采用与网易云移动端私人DJ 一致的**五道弧形声波**矢量设计，覆盖播放底栏、正在播放页（含舞台视图）、私人 FM 页与首页台历；开启后**不替换当前歌单**，下一首起立即生效：

<div align="center">

| 开启状态（私人DJ 激活） | 关闭状态（待机） |
| :---: | :---: |
| <img src="docs/aidj/icon-on.svg" alt="私人DJ开启" width="84" height="84" /> | <img src="docs/aidj/icon-off.svg" alt="私人DJ关闭" width="84" height="84" /> |
| 亮绿状态点（`#54D236`）常亮<br />前奏播放时显示可点击的 **「私人DJ 前奏解读中」** 徽章 | 右下角显示 **`DJ`** 字样<br />点击一键核验豆花音色并启用，再次点击平滑退出 |

</div>

- **严格锁定「豆花 / `F793-C2`」原声**：开启前自动调用网易云音色核验接口，仅播放官方豆花原声，绝不用其他音色或第三方 TTS 替代。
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

## 前奏实时叠加混音与纯净隔离

<div align="center">
  <img src="docs/aidj/promo-intro-mix.svg" alt="音乐前奏实时叠加混音 · 声学包络架构" width="100%" />
</div>

<br />

- **多段原声连播 + 丝滑侧链感**：支持多段豆花语音（如历史听歌记忆 + 乐评点评）以 `120ms` 自然换气无缝拼接；原曲前 `0.12s` 自然起声后经 `0.23s` 余弦平滑压低至伴奏层，解读结束后 `1.20s` 平滑回升，并自动匹配「音量均衡」增益与软限幅防削波。
- **智能混音 / 淡入淡出全路径避让**：自然播完切歌与手动点击切歌均自动避让私人DJ 解读；歌曲临近结尾才开启私人DJ 时也会自动撤防已挂起的过渡效果，彻底消除串音与开口吃音。
- **严格隐私与数据隔离**：签名语音链接与解码缓存仅驻留内存，绝不写入 `session.json`、听歌历史或本地缓存，不触发红心、评论与打卡；退出登录、切换账号或进入「一起听」时自动中断语音并清空内存缓存。

---

<a id="download"></a>

## 下载与本地构建

- **直接安装**：前往 [Releases](https://github.com/Sarff11/cloudy-aidj/releases/latest) 下载最新 Windows 安装包；软件内更新源与更新日志均已独立指向本仓库，不会被上游官方更新覆写。
- **云端自动同步**：[.github/workflows/sync-upstream.yml](.github/workflows/sync-upstream.yml) 每日自动检测上游新稳定版、合并代码、运行全量 `go vet` 与 `-race` 并发检测，并自动发布签名更新。

### Windows 本地构建

安装 [go.mod](go.mod) 指定版本的 Go，在仓库根目录打开 PowerShell。脚本优先使用 PATH 中的 Go，也会检查 `GOROOT\bin` 和默认安装位置。模块缓存沿用 Go 的设置，可用 `-GoModCache` 指定其他目录。

```powershell
# 先核对 Go 和安装目录。此命令不会构建、同步或覆盖文件
.\scripts\sync-and-install.ps1 -CheckOnly

# 确认目标后，运行测试、构建、安装并启动
.\scripts\sync-and-install.ps1

# 也可以指定工具和独立目录，安装后暂不启动
.\scripts\sync-and-install.ps1 -Go 'D:\Tools\Go\bin\go.exe' -InstallDir "$env:LOCALAPPDATA\Cloudy-Test" -NoLaunch
```

脚本读取当前用户的 Cloudy 安装记录。没有记录时，默认使用 `%LOCALAPPDATA%\Programs\Cloudy`。便携版或同时安装多个版本时，请用 `-InstallDir` 指定目标文件夹。相对路径从运行命令时所在的目录计算。

安装会关闭目标目录中正在运行的 Cloudy 并替换 `Cloudy.exe`。首次替换时，原程序保存在仓库的 `backup\Cloudy-original.exe`。同一份源码只保留这份初始备份，切换安装目录前请另行备份。

仅在需要把上游最新稳定版合入**当前本地分支**时使用以下命令。请先保存改动，确认 Git 可用且 `upstream` 指向 `https://github.com/nya-owo/cloudy.git`。可用 `-Git` 指定 `git.exe` 路径。

```powershell
.\scripts\sync-and-install.ps1 -SyncUpstream -CheckOnly
.\scripts\sync-and-install.ps1 -SyncUpstream
```

---

## 本分支贡献者与致谢

- **维护者**：[@Sarff11](https://github.com/Sarff11)
- **AI 协作开发**：[Google Antigravity](https://github.com/google-antigravity) / [@gemini-cli](https://github.com/gemini-cli)
- **上游项目**：[nya-owo/cloudy](https://github.com/nya-owo/cloudy)（基于 [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic) 与 [MyGo](https://github.com/egoist/mygo)）
- **开源协议**：沿用上游 **GNU Affero General Public License v3.0 (AGPL-3.0)**，详见 [LICENSE](LICENSE)。

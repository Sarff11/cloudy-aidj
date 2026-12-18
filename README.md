# Cloudy AI DJ

基于 [nya-owo/cloudy](https://github.com/nya-owo/cloudy) 的个人自用分支，在保持原版原生体验与上游同步能力的前提下，直接内置了网易云音乐官方 **私人 DJ（豆花原声）全模式伴听** 与 **官方私人漫游场景 API**。

> 本项目为个人自用魔改分支，与网易云音乐官方无关，音乐与语音版权归各权利人所有。原版 Cloudy 的完整功能介绍与设计说明请查阅上游仓库 [nya-owo/cloudy](https://github.com/nya-owo/cloudy)。

## 相对上游新增的功能

- **内置网易云官方私人 DJ（严格锁定「豆花 / `F793-C2`」原声）**
  - 直接调用网易云音乐官方私人 DJ 音色核验与单曲/批量伴听接口，仅播放官方豆花原声，绝不使用其他播音员、本地改写或第三方 TTS 替代。
  - 支持多段个性化豆花解读（如历史听歌记忆 + 乐评点评）无缝顺序连播，并在后台批量预拉取与预缓存，切歌零等待。
- **全模式可用，无需替换当前歌单**
  - 覆盖 **私人 FM（推荐 / 熟悉 / 探索）**、**全部场景与风格漫游**、**心动模式**，以及 **普通歌单 / 我喜欢的音乐 / 每日推荐 / 专辑** 的常规播放。
  - 播放栏、正在播放页（含舞台视图）、私人 FM 页与首页台历均提供统一快捷开关（采用网易云移动端同款弧形声波图标：关闭显示 `DJ`，开启点亮绿色状态点），开启后不打断当前播放列表，关闭时平滑恢复原音乐音量。
- **网易云官方场景漫游（`SCENE_RCMD`）**
  - 登录账号后，「私人 FM」页内的 36 个官方语种 / 心情 / 场景 / 曲风（伤感、运动、助眠、放松、欢快、抒情、治愈、专注、情歌、R&B、下雨天、打游戏、说唱、K-Pop、国风、咖啡馆、粤语等）直连网易云官方个性化场景漫游接口，并支持全部叠加豆花伴听解读；未登录或组合筛选自动平滑回退歌单漫游。
- **音乐前奏实时叠加混音 + 伴奏平滑自动避让**
  - 遵循网易云官方 `fadeInOut` 行为：歌曲前奏立即响起并柔和压低至伴奏层，豆花原声叠加在前奏之上同步解读，解读结束后音乐平滑淡回原音量。
  - 支持任意采样率歌曲（含高解析度 FLAC）实时重采样混音；暂停/继续严格同步；拖动进度条或关闭开关可随时平滑跳过当前解读。
- **纯净隔离，不污染听歌数据**
  - 临时解读语音地址仅驻留内存并在切换账号/登出时自动清空，绝不写入 `session.json`、听歌历史或歌曲缓存，也不触发红心、评论或打卡。
- **独立更新源与上游自动同步**
  - 更新通道指向本仓库 Releases，不会被上游原版覆盖。
  - 内置 [.github/workflows/sync-upstream.yml](.github/workflows/sync-upstream.yml) 每日自动检测上游新稳定版并合并发布签名更新；本地亦可通过 [scripts/sync-and-install.ps1](scripts/sync-and-install.ps1) 一键同步编译安装。

## 本地构建与同步

环境要求：Go（版本见 `go.mod`）。

```powershell
# 编译 Windows 生产版并安装到 E:\Cloudy\Cloudy.exe（自动备份原版）
.\scripts\sync-and-install.ps1

# 拉取上游 nya-owo/cloudy 最新稳定版并重新编译安装
.\scripts\sync-and-install.ps1 -SyncUpstream
```

## 本分支贡献者

- **维护者**：[@Sarff11](https://github.com/Sarff11)
- **AI 协作开发**：[Google Antigravity](https://github.com/google-antigravity) / [@gemini-cli](https://github.com/gemini-cli)

## 致谢与协议

- 上游项目：[nya-owo/cloudy](https://github.com/nya-owo/cloudy)（基于 [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic) 与 [MyGo](https://github.com/nya-owo/mygo)）
- 本分支沿用上游的 **GNU Affero General Public License v3.0 (AGPL-3.0)** 协议，详见 [LICENSE](LICENSE)。

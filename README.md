# Cloudy AI DJ

基于 [nya-owo/cloudy](https://github.com/nya-owo/cloudy) 的个人自用分支，在保持原版原生体验与上游同步能力的前提下，直接内置了网易云音乐官方 **私人 DJ（豆花原声）伴听** 功能。

> 本项目为个人自用魔改分支，与网易云音乐官方无关，音乐与语音版权归各权利人所有。原版 Cloudy 的完整功能介绍与设计说明请查阅上游仓库 [nya-owo/cloudy](https://github.com/nya-owo/cloudy)。

## 相对上游新增的功能

- **内置网易云官方私人 DJ（严格锁定「豆花 / `F793-C2`」原声）**
  - 直接调用网易云音乐官方私人 DJ 接口并核对音色标识，仅播放官方豆花原声，绝不使用其他播音员、本地改写或第三方 TTS 替代。
- **音乐前奏实时叠加混音 + 伴奏平滑自动避让**
  - 遵循网易云官方 `fadeInOut` 行为：歌曲前奏立即响起并柔和压低至伴奏层，豆花原声叠加在前奏之上同步解读，解读结束后音乐平滑淡回原音量。
  - 支持任意采样率歌曲（含高解析度 FLAC）实时重采样混音；暂停/继续严格同步；拖动进度条可随时平滑跳过当前解读。
- **常规播放随时开关，退出自动恢复原歌单**
  - 底栏工具区（窄窗口时收进「歌曲详情」菜单）与「正在播放页 / 舞台视图」均提供 **豆花伴听** 快捷开关；开启时自动快照当前队列、播放进度与状态，关闭时一键恢复。
  - 「私人 FM」页及首页台历私人 FM 卡片同步新增 **AI DJ** 模式。
- **纯净隔离，不污染听歌数据**
  - 临时解读语音地址仅驻留内存，绝不写入 `session.json`、听歌历史或歌曲缓存，也不触发红心、评论或打卡。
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

- 上游项目：[nya-owo/cloudy](https://github.com/nya-owo/cloudy)（基于 [egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic) 与 [MyGo](https://github.com/egoist/mygo)）
- 本分支沿用上游的 **GNU Affero General Public License v3.0 (AGPL-3.0)** 协议，详见 [LICENSE](LICENSE)。

<div align="center">

<img src="resources/icon.png" width="128" alt="Cloudy icon">

# Cloudy

**A native, lightweight third-party desktop client for NetEase Cloud Music**

[简体中文](README.md) · English

### [cloudy-music.cn](https://cloudy-music.cn)

[![Latest release](https://img.shields.io/github/v/release/nya-owo/cloudy?label=release&color=e0606a)](https://github.com/nya-owo/cloudy/releases/latest)
[![Tests](https://img.shields.io/github/actions/workflow/status/nya-owo/cloudy/test.yml?branch=main&label=tests)](https://github.com/nya-owo/cloudy/actions/workflows/test.yml)
[![Stars](https://img.shields.io/github/stars/nya-owo/cloudy?label=Stars&color=e0606a)](https://github.com/nya-owo/cloudy/stargazers)
![Platforms](https://img.shields.io/badge/Windows%20%C2%B7%20macOS%20%C2%B7%20Linux-555)
[![License](https://img.shields.io/badge/license-AGPL--3.0-555)](LICENSE)

[Website](https://cloudy-music.cn) · [Download](#download) · [A look around](#a-look-around) · [Features](#features) · [Project activity](#project-activity) · [Building](#building) · [Changelog (Chinese)](CHANGELOG.md)

<img src="docs/media/demo-nowplaying.webp" width="860" alt="The Now Playing page: lyrics light up word by word, and the whole page takes the colors of the new cover when the song changes">

</div>

Cloudy is a free and open-source desktop app for [NetEase Cloud Music](https://music.163.com) (网易云音乐), a music streaming service in China. It is written in Go with [MyGo](https://github.com/egoist/mygo), a native UI framework. The app draws its whole interface itself and uses no WebView, and the Windows installer is about 19 MB.

nya ([@nya-owo](https://github.com/nya-owo)) maintains Cloudy. It began as a modified version of egoist's mygo-cloudmusic, which has since been archived; egoist's current project is [egoist/mygo-music](https://github.com/egoist/mygo-music).

Cloudy is not affiliated with NetEase, and all music belongs to its rights holders. The songs, artists, playlists and desktops in the pictures below are made up for demonstration.

> [!NOTE]
> The app's interface is in Simplified Chinese only for now. This page gives the Chinese name of a feature where it helps you find it in the app.

## A look around

### The cover colors the whole page

The background of Now Playing takes its colors from the current cover, so each song changes the mood of the page.

<img src="docs/media/cover-colors.webp" alt="Now Playing with six different songs, each background colored by its cover">

There are ten backgrounds. Still has three styles: the cover's main colors, the cover melted into a soft picture, and the same flowing slowly with the music. Still, Smoke, Silk and Latent (隐现) follow the cover. The others have palettes of their own and can be set to follow it too. Silk stirs under the mouse and swells a little with the bass. Ripples is a summer pool where each drum hit sends out a ring. Latent lays a grid of square pixels over flowing cover colors, runs faster on the beat, and lets you set the pixel size, speed and distortion.

<img src="docs/media/backdrops.webp" alt="Ten Now Playing backgrounds: Silk, Smoke, Latent, Still, Aurora, Deep Sea, Starry Sky, Ripples, Bokeh and Moonlit Night">

### A home page that turns like a desk calendar

Daily picks, style picks, Private Radar, Private FM and the weekly listening report have a page each. Pull a card up, or click a bookmark on the right, and the sheet turns toward you.

<img src="docs/media/demo-calendar.webp" alt="Turning the pages of the desk calendar on the home page">

### Liquid glass

The playback bar, menus, dialogs and settings can be made of glass that refracts the covers passing beneath it and picks up their colors. Each place can use either liquid or frosted glass.

<img src="docs/media/demo-glass.webp" alt="Covers sliding beneath the liquid glass playback bar as the home page scrolls">

The glass comes in five kinds: Clear (透明), Thin (薄玻璃), Regular (普通), Panel (面板) and Classic (经典). Clear, the most transparent one, is the default.

<img src="docs/media/glass-looks.webp" alt="The same playback bar in five kinds of liquid glass, from top to bottom: Classic, Clear, Thin, Regular and Panel">

Sliders in settings, sound effects, volume and desktop lyrics are a row of ticks (the equalizer keeps its own). Those in settings and sound effects snap when you drag near the default, and a double click returns to it.

For every kind but Classic, sliders set the blur, refraction, tint, vividness, highlights and the tint at both ends of the playback bar, and you see the result as you drag. Each kind remembers its own values and can be reset with one click.

<img src="docs/media/demo-tune.webp" alt="Dragging tick sliders in settings while the blur, refraction, vividness and tint of the glass follow; a double click returns to the default">

### Lyrics in motion

The 律动 view has six lyric styles. Their motion can be calm, standard or chaotic, and words can throw sparks as they are sung.

- **Flow** (流光): the default
- **Cloud Steps** (云阶): a line pops up in staggered steps
- **Confide** (倾诉): a few rows of large text, each word growing as it is sung
- **Letter** (尺素): the whole song on one page. Words surface behind a typing cursor, and the view pulls back at the end to show the full text
- **Mindscape** (心象): a line scattered into a cloud of words. The one being sung grows and glows, then drifts outward
- **Scenes** (换景): the set changes with each section of the song. There is one set so far, Retro Paper, with ruled paper, line fields and clippings

<img src="docs/media/demo-flow.webp" alt="The six lyric styles one after another: Flow, Cloud Steps, Confide, Letter, Mindscape and Scenes">

### Lyrics that stay on your desktop

Desktop lyrics run horizontally or vertically. The mini window is a small cover that stays on top, with the lyrics right on it. On Windows, lyrics can also sit in the empty part of the taskbar.

<img src="docs/media/desktop.jpg" alt="The mini window, vertical desktop lyrics and taskbar lyrics on a desktop">

### See what you hear

The analysis page shows the stereo spectrum, a spectrogram, loudness (LUFS), peaks, tempo (BPM) and musical key in real time.

<img src="docs/media/demo-analysis.webp" alt="The song analysis page">

### Settings you can see

The pages for Now Playing, lyrics and appearance open with a live picture you can work on directly, so a change shows at once. Each row below it is a name and one control. Explanations appear when you hover over a name, and there is a search box at the top left.

<img src="docs/media/settings.jpg" alt="Now Playing settings, choosing a background">

## Features

**Listening**

- Word-by-word lyrics whose long notes grow and glow, with the original, romanization and translation a click away
- Desktop lyrics, horizontal or vertical, in five styles, with your choice of colors and fonts. They can be locked, and on Windows they also show over full-screen apps
- Taskbar lyrics (Windows): hover to skip, pause or like a song, and scroll to change the volume
- A mini window that stays on top, with skipping, seeking and volume
- Listen Together: hear the same song in sync with a friend, who can join from the official NetEase Cloud Music phone app
- Sound effects: 9 presets, a 10-band equalizer, 8D and 360° surround, and controls for bass, sound stage, vocals and reverb
- Smart effects that follow the genre, or the mood of the song and its lyrics
- Smart mixing: finds the tempo, beats and key of two songs and joins them where they fit. Optional AI models, downloaded on request, separate drums, bass and vocals for the transition
- Volume leveling, gapless playback and crossfades
- Exclusive mode (Windows and macOS): takes over the sound device and outputs each song at its own sample rate
- Song recognition (Windows): identifies what the computer is playing or the microphone hears, and carries on from that point in the song
- Quality from standard to Hi-Res and master, streamed while it downloads

**Finding and keeping music**

- Style Roaming: combine languages, moods, occasions and genres
- Private FM, Heartbeat Mode, past daily picks and weekly reports
- Cloud drive: upload, delete, and read the lyrics you uploaded
- Downloads sorted into folders by artist and album, with custom file names and embedded tags, cover and lyrics
- Local music: MP3, FLAC, OGG, WAV, AIFF and DSD, plus M4A and WMA on Windows. Local songs can be added to playlists
- Private messages, comments and song encyclopedia entries
- Batch actions in playlists, albums and search results, and drag to reorder your own playlists
- Podcasts, which can be transcribed into captions on your own computer (Qwen3-ASR)

**Interface and motion**

- Panels grow out of the button that opened them and go back into it
- Covers fly between cards and detail pages
- Switching between light and dark spreads the new theme in a circle from the button
- Pick an accent color, or follow the system or the cover. Your own picture can be the background
- App icons: gradient, solid color, a Siamese cat or your own picture
- Separate fonts for Chinese, English and Japanese
- A sidebar you can reorder and trim
- Power saving mode turns off glass, glow and moving backgrounds together

**Everyday details**

- Taskbar thumbnail with the cover and playback buttons (Windows)
- Global shortcuts, each of which can be recorded or turned off
- Discord status showing the current song
- Single instance, start at login, system tray
- Frees memory while it sits quietly in the background
- Performance panel: memory, CPU and frame rate in the title bar
- Touch input (experimental, Windows only)
- Updates inside the app, with optional mirrors and a preview channel
- Compatibility display mode (Windows) for garbled pictures or wrong colors
- AI control: Claude Code and Codex can operate Cloudy through the [cloudy-dev MCP server](mcp/README.md) (documented in Chinese)

QR code sign-in, search, charts, artist and album pages, restoring the last queue and caching played songs come from the original project.

## Download

Download from the [website](https://cloudy-music.cn) or from [Releases](https://github.com/nya-owo/cloudy/releases/latest), where the installers are at the top of the file list. The current stable version is 1.5.10. `amd64` means x64 / Intel, and `arm64` means ARM64 / Apple silicon.

| System | File | Status |
|---|---|---|
| Windows | `Cloudy-<version>-<arch>-windows-setup.exe` | Main platform |
| macOS 13.0+ | `Cloudy-<version>-<arch>-macos.dmg` | Experimental |
| Linux | `Cloudy-<version>-<arch>-linux.deb` | Experimental |

<details>
<summary><b>Windows</b>: "Windows protected your PC"</summary>

The installer has no code signature, so Windows may stop it. Click "More info", then "Run anyway".

</details>

<details>
<summary><b>macOS</b>: "Cloudy is damaged and can't be opened"</summary>

Download the `.dmg` for your processor and drag Cloudy into Applications. The app is not signed or notarized by Apple. If macOS says it is damaged the first time you open it, run this once in Terminal:

```bash
xattr -cr /Applications/Cloudy.app
```

You can also install the latest version with one command, which macOS doesn't block:

```bash
curl -fsSL https://github.com/nya-owo/cloudy/releases/latest/download/install.sh | sh
```

Unsigned macOS builds keep your sign-in in a private file (`0600`) in the user data folder. This avoids repeated keychain prompts and lost sign-ins after automatic updates.

</details>

<details>
<summary><b>Linux</b>: installing, and known limits</summary>

The command above is the recommended way. It installs into `~/.local` without root, and the app can then update itself. It needs GTK 4.14 or later (Ubuntu 24.04, Debian 13, Fedora 40 and up). On older systems the same command installs 1.5.3, the last version built on GTK 3, which gets no more updates. On Debian and Ubuntu you can also install the `.deb` with `sudo apt install ./Cloudy-*-linux.deb`, but that copy can't update itself. Sound goes through PulseAudio or PipeWire, or ALSA when neither is there. Your sign-in is kept in the system keyring, or in a private file if there is no keyring service.

Linux has not been tested much on real machines. These are missing or limited:

- On Wayland, window positions aren't remembered, global shortcuts need the system's permission, and locked desktop lyrics have no unlock button on hover (unlock them from the tray)
- No song recognition, taskbar lyrics, taskbar thumbnail or exclusive mode
- No choice of audio output device
- No M4A or WMA playback
- Local music folders don't refresh by themselves

When you report a problem, please include your distribution and desktop environment (GNOME, KDE…, and X11 or Wayland).

</details>

## Project activity

Cloudy is under active development. As of December 31, 2026, two months after this repository was created:

- 1,100+ stars and 110+ forks
- About 19,000 installer downloads from GitHub Releases, not counting automatic updates or downloads from the website
- 420+ merged pull requests, around 50 of them from contributors other than the maintainer
- 340+ closed issues

How it is maintained:

- **Changes** go through an issue, a small branch and a pull request. [AGENTS.md](AGENTS.md) sets out the process and how closely each kind of change is checked.
- **Tests**: about 1,900 Go tests. [CI](.github/workflows/test.yml) runs them on Windows and Linux for every pull request and every push to main, and also builds and vets the code for macOS.
- **Releases** come in a stable and a preview channel. Changes normally spend three to five days in previews before a stable release. Update packages are signed, and each release build waits for the maintainer's approval. See [RELEASING.md](RELEASING.md).

## Feedback and contributing

- Report bugs and suggest features in [Issues](https://github.com/nya-owo/cloudy/issues).
- Without a GitHub account, use the [feedback page](https://cloudy-music.cn/feedback/) (in Chinese).
- There is a QQ group for users: 573579446.
- New pull requests are limited to collaborators for the time being, as one person can't review them all. Those already open stay open. [Issue 862](https://github.com/nya-owo/cloudy/issues/862) will say when this changes.

## Building

You need Go 1.27.3 or later.

```bash
go tool mygo dev                 # run in development mode
go tool mygo build               # package into build/
go test -timeout 45m ./...       # run the tests (internal/app takes longer than the default 10 minutes)
go run ./scripts/testshard       # run internal/app alone, in 8 processes side by side
```

## Support Cloudy

- [Afdian (爱发电)](https://ifdian.net/a/nya12138)
- [WeChat Pay and Alipay](docs/sponsor.md)

## Contributors

<a href="https://github.com/nya-owo/cloudy/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=nya-owo/cloudy" alt="Contributors">
</a>

**nya-owo** develops and maintains Cloudy with the help of two AI coding assistants, **Claude** (Anthropic) and **OpenAI Codex**. Thank you to everyone who has opened a pull request or an issue.

## Acknowledgements

- [egoist/mygo-music](https://github.com/egoist/mygo-music): the current project of egoist, the original author. Cloudy is modified from its predecessor, mygo-cloudmusic (archived)
- [MyGo](https://github.com/egoist/mygo): the native UI and app framework
- [Lucide](https://lucide.dev): some of the icons (ISC license)
- [NeteaseCloudMusicApi](https://github.com/Binaryify/NeteaseCloudMusicApi): reference for eapi encryption and the sign-in flow
- [folia-major](https://github.com/chthollyphile/folia-major): reference for lyric animations
- [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx), [Qwen3-ASR](https://github.com/QwenLM/Qwen3-ASR) and [Silero VAD](https://github.com/snakers4/silero-vad): speech recognition on your own computer
- [Beat This!](https://github.com/CPJKU/beat_this) and [HTDemucs](https://github.com/facebookresearch/demucs): beat tracking and source separation for smart mixing

## License

[AGPL-3.0](LICENSE)

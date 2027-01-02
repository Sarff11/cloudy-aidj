# Cloudy 音源插件制作规范

适用于 Cloudy 1.5.5 及以后。英文版是 [plugins.md](plugins.md)，两份内容一致；有出入时以英文版为准。

Cloudy 从「音源」放音乐。本地文件是一个音源（`local`），由 Cloudy 自己管理；其他音源都是插件。mygo-music（egoist/mygo-music）的插件可以直接在 Cloudy 里用；为 Cloudy 写的插件也能在 mygo-music 里用，mygo-music 会忽略 Cloudy 的扩展部分。

这份规范在 Go 代码里对应 `internal/music`：数据类型在 `music.go`，`Ref` 在 `ref.go`，每个音源都要做的事在 `source.go`，Cloudy 的扩展在 `ext.go`。插件返回的 JSON 就是这些类型的 JSON。这份文档写的是 Go 代码里没写的部分：文件、调用和规则。

官方网易云插件 [nya-owo/cloudy-netease](https://github.com/nya-owo/cloudy-netease) 实现了这里的全部内容，可以直接当例子看。

## 快速上手

1. 建一个文件夹，放 `plugin.json` 和一个 JavaScript 文件（比如 `index.js`）。
2. 在 `plugin.json` 里写好 `id`、`name`、`version`、`main` 和要访问的域名（`permissions.network`）。
3. 在 `index.js` 里导出 `search`、`stream` 等函数，见下面的「每个音源都做的事」。
4. 在 Cloudy 的 设置 › 插件 › 添加插件… 里选这个文件夹，或者填你的 GitHub 仓库地址（仓库要发布一个带 `plugin.json` 和 `index.js` 的 release）。
5. 想用 Cloudy 的每日推荐、评论、歌单管理等页面，再按「Cloudy 的扩展」导出 `cloudy` 对象，并在 `cloudy.extensions` 里声明。

插件运行在 moejs（一个嵌入式 JavaScript 引擎）里，不是浏览器，也不是 Node.js。能用的全局对象见最后的「宿主服务」。

## 文件

一个插件是一个文件夹（或者它的 zip），里面有 `plugin.json` 和它指定的一个 JavaScript 文件。

```json
{
  "id": "netease",
  "name": "网易云音乐",
  "version": "1.0.0",
  "main": "index.js",
  "playback": "stream",
  "minAppVersion": "0.1.20",
  "permissions": { "network": ["*.music.163.com", "*.126.net"] },
  "requestHeaders": [{ "hosts": ["*.126.net"], "headers": { "Referer": "https://music.163.com/" } }],
  "cloudy": {
    "api": 1,
    "minVersion": "1.5.5",
    "extensions": { "discover": 1, "radio": 1, "library": 1, "threads": 1, "songInfo": 1,
                    "podcasts": 1, "social": 1, "cloud": 1, "scrobble": 1, "listening": 1,
                    "download": 1, "membership": 1 },
    "qualities": [{ "id": "standard", "label": "标准" }, { "id": "exhigh", "label": "极高" },
                  { "id": "lossless", "label": "无损" }],
    "services": ["secrets", "files", "playerState", "audioClip", "emit"],
    "claims": "netease"
  }
}
```

除了 `cloudy` 和 `color`，其他字段都是 mygo-music 的清单格式。`color` 是可选的音源颜色，写成 `#rrggbb`（比如 `"#e5484d"`）：登录窗口选中这个音源时窗口会带上这个颜色，账号的标记也用它画。不写就是中性的灰色。`cloudy` 里的字段：

- `api`：这份规范的版本，现在是 1。Cloudy 只加载它认识的 `api`；更新的版本表示插件需要更新的 Cloudy。
- `minVersion`：插件能用的最旧的 Cloudy 版本。
- `extensions`：插件实现了下面哪些扩展组，以及写的是每组的哪个版本。插件有某个组、而且版本是 Cloudy 认识的，Cloudy 才显示这个组对应的页面和按钮。
- `qualities`：插件提供的音质，从低到高排。设置 › 播放 的「播放音质」按 `label` 列出它们，有几个音源时可以切换音源；播放时 `stream` 收到的 `quality` 是用户选的那一项的 `id`，用户没选过时是中间那一项。主平台排在第一个。播放这个插件的歌时，歌曲菜单的「音质」列的也是这些；下载它的歌也按这个音质。不写 `qualities` 时，按 mygo-music 的 `standard`、`high`、`lossless`。
  只有会员能用的档位用 `needs` 写明，见[会员](#会员)。
- `signInMethods`（可不写）：让用户在登录窗口里选的几种登录方式，见[登录](#登录)。
- `services`：插件要用的宿主服务（见最后一节）。插件只能用它列出的服务。
- `claims`：插件接管 Cloudy 以前自己保存的东西。目前只有 `netease`，即 Cloudy 1.x 存在系统钥匙串（或私有会话文件）里的网易云登录。只有官方插件（带 Cloudy 密钥签名的 `cloudy.sig`）能接管；没签名的插件写了 `claims` 会被忽略，插件照常加载。发布时把 `cloudy.sig` 放在 zip 旁边，内容是整个 zip 字节的 base64 Ed25519 签名。从文件夹安装的插件都算没签名。清单里叫 `official` 的字段一律忽略。

### 插件设置

需要用户填的设置写在顶层的 `settings` 里（mygo-music 的字段）。默认显示在 设置 › 插件 › 这个插件 的「插件设置」里；写了 `page` 的，显示在 Cloudy 设置的那一页里，排在 Cloudy 自己的设置下面，标题是插件名：

```json
"settings": [
  { "key": "region", "label": "地区", "help": "你的账号在哪个地区", "type": "select",
    "options": [{ "value": "cn", "label": "中国大陆" }, { "value": "intl", "label": "其他地区" }] },
  { "key": "token", "label": "API 令牌", "type": "password", "link": "https://example.com/token" },
  { "key": "lossless", "label": "优先无损", "type": "boolean", "page": "playback" }
]
```

- `type` 可以是 `text`（默认）、`password`、`boolean`、`select`、`file` 或 `action`。不认识的类型按文本显示。值都是字符串：开关是 `"true"` 或 `"false"`，单选是选中项的 `value`。
- `file` 让用户选一个文件，可以用 `accept` 限定扩展名（如 `[".js", ".json"]`）。插件必须导出 `setSetting`，它会收到 `{key, value, file: {name, content}}`：`content` 是 UTF-8 文本，最大 4 MB，开头的 BOM 已去掉。需要的内容要自己存（用 `files` 服务），Cloudy 只把文件名存为设置的值。抛出错误就算拒绝这个文件。用户移除文件时，`setSetting` 收到空的 `value`，没有 `file`。
- `action` 是一个按钮，文字写在 `button` 里（不写就是「执行」），用来做测速这类不是填值的事。点击后调用插件导出的 `action({key, signal})`，返回的字符串或抛出的错误信息会显示给用户。最长 2 分钟，不会挡住其他调用。
- `label`、`help`、`button` 和选项的 `label` 都会经过插件的翻译文件（`locales/`）。`help` 在鼠标停在这一行上时显示。
- `link` 会加一个「去获取」按钮，打开获取这个值的网页。
- `page` 可以是 `playback`（播放）、`nowPlaying`（播放页）、`lyrics`（歌词）、`appearance`（外观）、`home`（首页与侧栏）、`storage`（下载与缓存）、`shortcuts`（快捷键）、`system`（系统）。写别的值或不写，就留在插件自己的页面。两种位置都能被设置搜索搜到。账号页是网易云专用的，插件不能放进去。
- 文本在用户按回车或离开输入框时写入，不会每打一个字就写一次。插件如果导出了 `setSetting({key, value})`，每个值写入前会先交给它检查；它抛出错误就算拒绝，错误信息会显示给用户。
- 用 `host.setting(key)` 读值。用户没设置过时是空字符串，所以要有默认值。
- Cloudy 自己的设置不会被插件替换，而是跟着插件的声明变：比如插件的 `qualities` 决定它那一行音质有哪些选项。Cloudy 已经有的设置（音质、登录、下载）不要再声明一遍，直接从调用的参数里读。

### 数据和权限

- 插件的数据按「插件 ID + 来源」区分。签名状态变化只影响 `claims`。
- 换了主脚本、要运行的程序列表或匹配到的辅助程序，需要用户重新授权。
- 重新安装本地插件会保留设置，但登录凭据清空，运行程序的授权也要重新给。
- 辅助程序在插件的数据目录里启动。

### 只有用户知道的域名

`permissions.network` 里除了域名，还可以写 `{setting:key}`：指插件自己那个 `text` 设置里填的地址，比如用户自己的服务器，或者导入的脚本要访问的接口。

```json
"settings": [{ "key": "server", "label": "服务器地址" }],
"permissions": { "network": ["{setting:server}"] },
"requestHeaders": [{ "hosts": ["{setting:server}"], "headers": { "Cookie": "token={storage:token}" } }]
```

- 值可以是网址或域名，也可以是多个，用逗号、空格或换行分开。里面的 `*` 不算数。
- 改了以后，下一个请求就生效。
- 设置只有用户能写，所以插件没法给自己扩大权限。安装时，域名的位置会显示「你在“服务器地址”里填写的地址」。
- 能用这个就不要申请 `*`。
- 歌曲地址（`stream`）带的请求头，包括 `requestHeaders` 里的，只发给这个地址的域名和它的子域名。服务器再跳转到别的域名时（比如歌曲放在对象存储上），只带 `User-Agent` 和 `Referer`。跳转后的地址也要令牌的，请在插件里直接返回最终地址。

### 登录

导出了 `signIn` 的插件，在「设置 › 插件」自己的页面上会有一行账号：显示 `account` 返回的人，以及「登录」或「退出登录」（后者要导出 `signOut`）。它也会出现在登录窗口左边的音源列表里，和网易云放在一起。不要再为这些做设置项。登录或退出之后、打开页面时、以及插件调用 `host.emit("accountChanged")` 时（`services` 里要写 `emit`，比如登录过期），Cloudy 都会重新调用 `account`。

`signIn({signal})` 最长 10 分钟，期间登录窗口显示最近一次 `host.signInPrompt` 的内容：

- `qr` 是文本，由 Cloudy 画成二维码。服务直接给二维码图片的，用 `qrImage`：base64 的 PNG 或 JPEG，也可以是 `data:` 网址，最大 512 KB，边长 21 到 1024 像素。
- `text` 说明要做什么，或者进行到哪一步。
- 有人扫了码，就传 `scanned: true`，知道是谁的话带上 `name` 和 `avatar`。再传新的 `qr` 或 `qrImage` 就重新开始。

服务有几种登录方式的，在 `cloudy` 里用 `signInMethods` 列出来，最多四种，最常用的放第一个，名字要短：

```json
"signInMethods": [{ "id": "qq", "label": "QQ" }, { "id": "wechat", "label": "微信" }]
```

登录窗口会显示切换，`signIn({signal, method})` 收到选中那种的 `id`。用户换一种时，`signal` 会中止，再用新的 `method` 重新调用 `signIn`；下次登录从上次选的那种开始。1.5.5-preview.4 之后才有这个切换，更早的 Cloudy 不传 `method`，没收到就按第一种处理。

`host.signInPrompt` 的内容会显示给当前正在进行的登录，所以 `signal` 中止后不要再调用它。Cloudy 会丢掉中止的 `signIn` 在结束前说的话，但最多等它一秒，就开始下一次登录。

最后返回 `Account`。缺少设置时抛出 `setup` 错误并写明原因，原因会显示在登录窗口里。用户关掉窗口或换到别的音源时 `signal` 会中止：把它传给 `fetch`，并停止轮询。

### 会员

`qualities` 里要会员才能用的档位，在 `needs` 里写明是哪种会员：

```json
{ "id": "master", "label": "母带",
  "needs": { "label": "SVIP", "name": "超级会员", "color": "#ecca90", "plans": ["svip"] } }
```

- `label` 是菜单里这一档旁边的小标签，写一个词就好。`name`（可不写）是会员的全名，用在设置 › 播放，以及「开通超级会员后才能使用」这样的提示里。
- `color`（可不写）是标签的底色，写成 `#rrggbb`，文字颜色由 Cloudy 选看得清的。不写就是灰色。
- `plans` 是哪些会员能用这一档，写会员的 `id`，和 `cloudy.membership.memberships` 返回的对应：`[{ id, name, level, expires, color }]`，最高的放第一个，除了 `name` 都可以不写。`expires` 是毫秒时间戳。第一个会显示在用户名字旁边。

插件是主平台，并且有 `membership` 扩展组时，Cloudy 会锁住用户的会员用不了的档位：没登录，或者没有 `plans` 里的任何一种。`memberships` 还没返回时不锁；用户有一种没写 `id` 的会员时不锁；没写 `plans` 的档位也不锁。不是主平台的音源只显示标签。锁只是提示：不管 `quality` 是什么，`stream` 都要返回用户能听的最好的那一档。

`membership` 组里的 `importCookie` 可以不写，只有网易云的登录窗口会用到它。

`needs`、`id` 和 `color` 是 1.5.5-preview.4 之后才有的，更早的 Cloudy 会忽略它们。

### 启用、只用于匹配、停用

用户可以在插件页面上把插件设成三档之一：

- **启用**：默认。
- **只用于匹配**：只有同时导出 `search` 和 `lyrics` 的插件才有这一档。插件不出现在搜索、首页和登录窗口里，它的歌不能播；Cloudy 只在本地歌曲没有歌词时，用歌名、歌手和时长调用 `search`，确定是同一首歌后再调用 `lyrics`。
- **停用**：插件不运行，它的设置也不显示。它的歌留在队列和歌单里，播放时提示插件已停用。

切换时插件会重新加载，所以不用自己处理这件事。

`host.webSignIn({url, cookiesOf, until, userAgent})` 打开的网页一开始没有任何人登录，关闭后 Cookie 和网页数据都会清掉，所以用户每次都可以换账号。`signal` 中止时窗口也会关闭。

`fetch(url, {redirect: "manual"})` 会原样返回重定向，用 `headers.get("location")` 和 `headers.getSetCookie()` 读取。每一跳的域名都要在网络权限里。

## 调用

Cloudy 按名字调用插件导出的函数，传一个参数：由具名参数组成的对象，然后读取返回值的 JSON。async 函数会被等待。

- 所有调用在同一个事件循环里交替执行。模块里的全局变量一直保留，直到这个运行时停止。卡死后重启、事件循环停止、运行程序的权限变化，都会丢掉模块状态。必须保留的东西要自己存起来（`host.storage` 或 `files` 服务）。
- 完全相同的并发读取共用一个结果。写操作在单独的队列里一个一个执行。新的登录会取消上一次还没完成的登录。
- 每个参数对象都带一个不可枚举的 `signal`（AbortSignal）。把它传给 `fetch(url, {signal})`，最后一个调用方取消时请求就会中止；不传的话，请求会继续跑完，Cloudy 丢掉结果。

### 每个音源都做的事

这些和 mygo-music 的名字、参数完全相同。

| 导出 | 参数 | 返回 |
| --- | --- | --- |
| `signIn` | | `Account` |
| `signOut` | | |
| `account` | | `Account` 或 null |
| `search` | `query`、`kind`（`tracks`、`albums`、`artists`、`playlists`、`shows`；Cloudy 还有 `users`）、`offset`；Cloudy 另加 `limit` | `SearchResult` |
| `suggest` | `query` | `string[]` |
| `playlists` | | `Playlist[]`，自己创建的和收藏的 |
| `playlist` | `id` | 带歌曲的 `Playlist` |
| `album` | `id` | `AlbumPage` |
| `artist` | `id` | `ArtistPage` |
| `liked` | `offset` | `Page` |
| `recent` | | `Track[]` |
| `isLiked` | `ids` | `{ [id]: boolean }` |
| `like`、`likeEpisode` | `id`、`on`，`like` 还有可选的 `extra` | |
| `createPlaylist` | `name` | `Playlist` |
| `renamePlaylist` | `id`、`name` | |
| `deletePlaylist` | `id` | |
| `addToPlaylist`、`removeFromPlaylist` | `id`、`trackIds`、可选的 `extras` | |
| `movePlaylistTrack` | `id`、`from`、`to` | |
| `savePlaylist`、`saveAlbum`、`followArtist`、`subscribeShow` | `id`、`on` | |
| `savedAlbums` | `offset` | `AlbumList` |
| `shows` | | `Show[]` |
| `show` | `id`、`offset` | `ShowPage` |
| `stations` | | `Station[]` |
| `stationNext` | `id` | `Track[]` |
| `comments` | `trackId`、`offset` | `CommentPage` |
| `likeComment` | `trackId`、`commentId`、`on` | |
| `postComment` | `trackId`、`text` | `Comment` |
| `lyrics` | `id`、可选的 `extra` | `Lyrics` |
| `played` | `id`、可选的 `extra` | |
| `stream` | `id`、`quality`、可选的 `extra`、可选的 `avoid`（曾返回损坏文件的主机名数组） | `Stream`，可带 `md5`（整个音频文件的 MD5，32 位十六进制字符串） |
| `home`、`browse` | 只有 `browse` 有 `page` | `Browse`（mygo-music 的；插件有 `discover` 扩展时，Cloudy 用自己的页面） |

Cloudy 不播放远程音源（`playback: "remote"` 和 `remote*` 导出）：这种插件能装上，但会提示不能播放。

### 必须做的和可以不做的

上面的导出分两层。

**必须做**：`search` 和 `stream`。少了其中一个，Cloudy 就既搜不到这个音源的歌，也播不了。只做歌词的插件（只用于匹配）是例外，它要做的是 `search` 和 `lyrics`。

**可以不做**：其他所有导出，包括账号（`signIn`、`account`、`signOut`）、歌单、喜欢、评论、电台。Cloudy 按插件导出了哪些函数来判断它能做什么：没导出的，对应的按钮和页面就不显示，不会报错。所以不要导出一个只会抛「不支持」的函数，直接不导出。

### 当主平台

用户可以在登录窗口里把一个已登录的音源「设为主平台」。主平台的账号就是 Cloudy 的账号：侧栏的歌单、红心、首页和搜索默认用的都是它。同一时间只有一个主平台，默认是网易云。

一个插件要能当主平台，必须导出：

| 导出 | 用途 |
| --- | --- |
| `signIn`、`account` | 登录，说明现在是谁 |
| `playlists` | 侧栏「我的歌单」 |
| `liked` | 红心：Cloudy 一页页读取，最多 5000 首 |

最好也导出：

- `signOut`：没有它，登录窗口里不会出现「退出登录」。
- `isLiked`、`like`：在列表里显示和切换红心。
- `createPlaylist`、`addToPlaylist`、`removeFromPlaylist`：「添加到歌单」，出现在歌曲列表、歌曲菜单、播放页和批量操作里。
- `saveAlbum`：专辑页的「收藏」。

用了 `cloudy.library` 扩展的插件，Cloudy 优先用扩展里的 `userPlaylists` 和 `likedIds`。

每日推荐、私人 FM、私信、一起听、云盘、听歌识曲这些功能，只有插件提供对应的 Cloudy 扩展时才会出现。换成没有这些扩展的主平台后，它们的入口会隐藏。

有 `threads` 时，歌曲、专辑、歌单和播客的评论按插件给它们的 `thread` 打开；没给 `thread` 的不显示评论。不是主平台的音源也一样。

有 `scrobble` 时，用户可以在设置的账号部分打开「计入听歌记录」，把听过的歌上报给主平台。默认关闭，每个音源分开设置，只上报主平台自己的歌。

「我的主页」列出用户的歌单和收藏的专辑，不需要 `social`；有 `social` 时还会显示关注数和粉丝数。

切换主平台时，Cloudy 会调用新主平台的 `account`，按它的账号重新加载歌单和红心。原来的主平台保持登录，它的账号在登录窗口里还能看到。主平台被停用或卸载后，Cloudy 退回网易云。

### Cloudy 的扩展

在一个导出下面，放若干组函数：

```js
export const cloudy = {
  discover: { async daily() { … }, async charts() { … } },
  threads: { async comments({ thread, offset, limit }) { … } },
}
```

Cloudy 调用 `cloudy.<组>.<函数>`，同样传一个对象。下面是版本 1 的各组，每个函数的参数和返回值；含义见 `internal/music/ext.go` 里同名的 Go 接口。

| 组 | 函数 | 参数 | 返回 |
| --- | --- | --- | --- |
| `membership` | `importCookie` | `text` | `Account` |
| | `memberships` | | `MemberPlan[]` |
| `discover` | `daily` | | `Track[]` |
| | `dislike` | `id` | `Track` 或 null，换上来的那首歌 |
| | `historyDates` | | `HistoryDays` |
| | `historyDaily` | `date`（YYYY-MM-DD） | `Track[]` |
| | `styles` | | `StyleCategory[]` |
| | `styleDaily` | | `StyleSongs` |
| | `saveStyleTags` | `category`、`tags` | |
| | `featured`、`highQuality` | `limit` | `Playlist[]` |
| | `recommended`、`charts` | | `Playlist[]` |
| | `category` | `category`、`limit` | `Playlist[]` |
| | `suggestions` | `query` | `Suggestions` |
| `radio` | `fm` | `mode` | `Track[]` |
| | `trash` | `id` | |
| | `heartMode` | `song`、`start`、`playlist` | `Track[]` |
| | `style` | `style`、`language`、`limit` | `Track[]` |
| `library` | `userPlaylists` | `user` | `{ made: Playlist[], saved: Playlist[] }` |
| | `summary` | `id` | 不带歌曲的 `Playlist` |
| | `moveTracks` | `playlist`、`ids`、`before`（"" 表示移到最后） | `string[]`，新的顺序 |
| | `likedIds` | `user` | `string[]` |
| | `details` | `ids` | `Track[]`，按 `ids` 的顺序 |
| | `artistSongs`、`artistAlbums` | `id`、`limit`、`offset` | `Page`、`AlbumList` |
| | `followedArtists` | | `Artist[]` |
| `threads` | `comments` | `thread`、`offset`、`limit` | `CommentPage`（第一页带 `hot`） |
| | `post` | `thread`、`text` | `Comment` |
| | `delete` | `thread`、`id` | |
| | `like` | `thread`、`id`、`on` | |
| | `counts` | `thread` | `Counts` |
| `songInfo` | `choruses` | `ids` | `{ [id]: Chorus }` |
| | `wiki` | `id` | `SongWiki`，带 `features` |
| | `tags` | `id` | `{ genres: string[], moods: string[] }` |
| | `redCount` | `id` | `RedCount` |
| | `artistIntro` | `id` | `ArtistIntro` |
| `podcasts` | `recommended` | | `Show[]` |
| | `hot` | `limit`、`offset` | `{ shows: Show[], more: boolean }` |
| | `created` | `user` | `Show[]` |
| | `liked` | `episodes` | `{ [id]: boolean }` |
| | `episodes` | `show`、`limit`、`offset` | `Page` |
| `social` | `user` | `id` | `User` |
| | `events` | `user`、`limit`、`before` | `EventPage` |
| | `ranking` | `user` | `Ranked[]` |
| | `listenTotal` | `user` | `ListenTotal` |
| | `plays` | `limit` | `Play[]` |
| `cloud` | `list` | | `CloudDrive`（`files` 每首一个，文件 id 不是歌曲 id） |
| | `delete` | `ids`（文件 id） | `string[]`，删掉的那些 |
| | `upload` | `file`（只在这次调用里有效的句柄）、`meta`（`UploadMeta`） | `string`，歌曲 id |
| | `lyrics` | `id` | `Lyrics` |
| `scrobble` | `start` | `play`（`ScrobblePlay`） | |
| | `end` | `play`、`seconds`、`ended` | |
| `listening` | `weekMinutes` | `start`（北京时间那一周周日的 Unix 毫秒）、`current` | `{ days: number[7], ok: boolean }` |
| | `listens` | `cursor`、`size` | `{ listens: Listen[], next: string }` |
| `download` | `stream` | `id`、`quality`、可选的 `extra` | `Stream` |
| `recognize` | `match` | `pcm`（base64 的小端 float32 单声道采样）、`rate`（Hz）；或者在声明 `fingerprintNCM1` 时传 `fingerprint` 和 `duration`（秒） | `Recognized[]` |
| `messages` | `conversations` | `offset` | `ConversationsPage` |
| | `history` | `user`、`before` | `HistoryPage` |
| | `send` | `user`、`message`（`Outgoing`） | `null` |
| | `read` | `user` | `null` |
| | `stickerGroups` | | `StickerGroup[]` |
| | `stickerPage` | `group`、`cursor` | `StickerPage` |
| | `emoji` | | `SmallEmoji[]` |
| `together` | `status` | | `RoomState` |
| | `create` | | `Room` |
| | `parse` | `text` | `Invitation` |
| | `link` | `room`、`inviter`、`song` | `string` |
| | `check` | `room` | `RoomCheck` |
| | `accept` | `room`、`inviter` | `Room` |
| | `invite` | `room`、`user` | `null` |
| | `sync` | `room` | `RoomSnapshot` |
| | `heartbeat` | `room`、`song`、`playing`、`progress` | `RoomBeat` |
| | `send` | `room`、`report` | `null` |
| | `replace` | `room`、`list` | `null` |
| | `end` | `room` | `RoomTotals` |

补充说明：

- 代表服务号的 `User` 要设 `system: true`，尤其是在 `messages.conversations` 里。Cloudy 推荐「一起听」邀请对象时会跳过它们。不写就是 false。
- `radio.fm` 的 `mode` 可以是 `DEFAULT`（平常的推荐）、`FAMILIAR` 或 `EXPLORE`；空字符串也是平常的推荐。
- `radio.style` 返回风格漫游要放的几首歌（`limit` 首），每次给不同的。`style` 是 `sad` `relax` `happy` `lyrical` `healing` `love` `uplifting` `classic` `sport` `sleep` `focus` `rainy` `gaming` `travel` `shower` `cafe` `dance` `screen` `rnb` `rap` `electronic` `rock` `folk` `guofeng` `light` `classical` `jazz` `blues` `dj` `anime` `latin` `funk` `country` `musical` `original` 之一；`language` 是 `chinese` `western` `cantonese` `japanese` `kpop` `french` `world` 之一。两个可以有一个为空。只返回确实符合的歌，没有就返回空列表。音源分辨不了的风格抛 `unsupported`，Cloudy 会改用搜到的歌单；没有这个函数的音源也一样。
- `messages.send` 的 `message.kind` 是 `text` 或 `sticker`。文字消息带 `text`。历史记录里用 `echoText` 返回原始纯文本，用来和本地刚发出的消息对上；卡片、表情和兜底文字不要带它。表情条目可以设 `classic`，表示方形的经典表情。表情消息带 `sticker`，包括来源 ID 和分组。收到的表情消息带 `sticker`，兜底的 `text` 用 `"[表情]"`。收到的消息还可以带歌曲、专辑或歌单卡片。历史记录的游标为 0 表示从最新的消息开始。用 `authoritative` 和 `exhausted` 区分「这一段已经完整」和「还有下一页」。
- 一起听的进度、心跳间隔和服务器时间戳都是毫秒。房间统计按歌曲数和秒数算。`link` 或 `heartbeat` 里 `song` 为空表示当前没有歌。`parse` 和 `check` 只用来预览，`accept` 才是加入房间。列表的 `mode` 是 `ORDER_LOOP`、`SINGLE_LOOP` 或 `RANDOM`；指令和上报的 `type` 是 `GOTO`、`NEXT`、`PLAY`、`PAUSE` 或 `PROGRESS`。指令的 `serverSeq` 是房间收到它的时间（房间的毫秒），房间开始时的那条指令是 0。

## 规则

- **ID 一律是字符串**，是音源自己的 ID，离开这个音源没有意义。一首歌靠「音源 + ID」（`Ref`）区分：两个音源可能都有一首 ID 为 186016 的歌。不要用 JavaScript 数字表示 ID：网易云的 ID 会超过 2^53。
- **插件返回的歌属于这个插件。** 不管插件怎么写，Cloudy 都会把它返回的每首歌的 `source` 改成这个插件，并去掉文件路径：插件不能冒充别的音源，也不能让 Cloudy 打开本地文件。
- **地址只能是网址**，`https://` 或 `http://` 开头。插件返回的内容和设置项的 `link` 里，其他地址都会被 Cloudy 去掉。
- **图片**在 URL 里用 `{size}` 标出尺寸的位置（如 `?param={size}y{size}`），Cloudy 会按显示的地方填进去。
- **`extra`** 是歌曲或歌单上插件自己的 JSON，Cloudy 原样保存、原样还给插件。只有插件自己需要的东西（价格、版权、标记）放这里，不要另起字段。`stream`、`lyrics`、`like`、`played` 和 `download.stream` 会收到这首歌的 `extra`；`addToPlaylist` 和 `removeFromPlaylist` 收到的是 `extras`，按歌曲 ID 对应每首歌的 `extra`。它只是省去再查一次：歌曲可能没有 `extra`（从链接打开的，或者插件开始提供之前保存的），也可能是旧的，所以只有 `id` 时也要能完成调用。
- **能播放不等于能保存。** Cloudy 只下载有 `download` 扩展的插件的歌，下载地址用 `download.stream` 的返回。没有这个扩展，插件的歌只能播放，不能下载。
- **`unavailable`、`badges`、`downloadable` 只是给界面的提示。** 音源没有版权时设 `takenDown`。`library.details` 要返回每首歌当前的提示和完整的 `extra`。没有检查过能不能播放时设 `availabilityUnknown`，这样只返回一部分信息时不会把一首灰掉的歌错误地改掉。最终以 `stream` 和 `download.stream` 的结果为准。
- **错误**要带 `code` 和 `message` 抛出：
  - `signIn`：没有登录；`setup`：缺少设置。
  - `noCopyright`：没有版权。它也算 `unavailable`，但下载时会显示单独的原因。
  - `unavailable`：跳过这首歌；`unsupported`：插件没实现这个操作。
  - 播放地址为空就是 `noStream`，Cloudy 会重试。`format` 要在 `message` 里写音频类型。
  - `refused`：服务拒绝了请求并给出了原因（比如喜欢列表满了、评论不让发），`message` 就是那个原因，会原样显示给用户。
  - `rateLimited`：被限流；`sendRejected`：消息被拒；`roomEnded`：房间已关闭；`roomSignIn`：登录过期导致房间结束（同时匹配 `music.ErrRoomEnded` 和 `music.ErrSignIn`）；`multiRoom`：邀请进的是更大的房间；`cloudFull`：云盘满了；`inPlaylist`：要添加的歌都已经在歌单里。这些代码对应固定的宿主错误。其他错误的 `message` 要向用户讲清楚出了什么问题。
- **听歌上报**用成对的 `start` 和 `end`，切得很快的歌也要配对。
- **音质 ID** 里 `lossless`、`hires` 和 `jymaster` 表示无损。
- **播放地址不保存**：Cloudy 从不保存 `url` 或 `headers`，需要时会重新请求。
- **音频格式**：`Stream` 可以是 MP3、FLAC、Ogg Vorbis 或 WAV，三个系统都能播；M4A、AAC 和 WMA 只有 Windows 能播。Cloudy 按文件开头的字节辨认格式；`type`（`mp3`、`flac`、`ogg`、`wav`、`m4a`、`aac`、`wma`）用来给缓存里的文件命名，不写就不进缓存。Ogg Vorbis 是 1.5.5-preview.4 之后才支持的，Opus 不能播。
- **下载格式**：可以是 MP3、FLAC、Ogg Vorbis、WAV 或 M4A。文件按开头的字节认格式、定扩展名，不看 `type`；其他格式会拒绝，并说明是什么格式。歌名、歌手、封面和歌词会写进 MP3 和 FLAC。其余格式原样保存，歌词放在旁边同名的 `.lrc` 里，Cloudy 靠自己的下载记录认出它是哪首歌；记录丢了，它就只是一首本地歌曲。1.5.5-preview.4 及更早的版本只能下载 MP3 和 FLAC。

## 宿主服务

全局的 `crypto.getRandomValues` 可以填充整数类型数组。

每个插件都能用 mygo-music 的 `host`：`platform`、`arch`、`dir`、`dataDir`、`storage`、`setting`、`t`、`language`、`removeDataDir`、`crypto.md5`、`crypto.aesEcbEncrypt`、`openURL`、`signInPrompt`、`waitForRedirect`、`webSignIn`、`spawn`，以及 `network`、`requestHeaders` 和 `process` 权限。

Cloudy 另外提供下面这些，插件要在 `services` 里写上才能用：

| 服务 | 作用 |
| --- | --- |
| `secrets` | `host.secrets.get(key)`、`set(key, value)`、`remove(key)`，在插件自己的钥匙串空间里存字符串。Cloudy 不用钥匙串的地方（没有钥匙串的 Linux 桌面、开发版和临时签名的 macOS 版），存在 `plugins/secrets` 下的私有文件里。不存在的键返回 `undefined`。 |
| `files` | `host.files.read(name)` 和 `write(name, text)`，读写插件数据目录 `files/` 下的 UTF-8 文件。用正斜杠的相对路径。 |
| `playerState` | `host.playerState()` 返回 `{track, positionMs, playing}`。`track` 是 `netease:123` 这样的 Ref 字符串。 |
| `audioClip` | `host.audioClip()` 会抛出不支持。听歌识曲的音频通过 `match` 传入。 |
| `fingerprintNCM1` | Cloudy 替 `recognize.match` 算好指纹，连同时长一起传给插件。没有可调用的宿主方法。 |
| `upload` | `host.upload.info(file)` 返回 Promise，结果是 `{name, size, md5}`：文件名、字节数和小写十六进制摘要。 |
| `upload` | `host.upload.post(file, {url, method, headers})` 返回 Promise，结果是 `{status}`。先调 `info`，然后它把选中的文件上传一次并报告进度。方法默认 POST，也可以用 PUT。 |
| `emit` | `host.emit(topic, data)` 把一个主题和 JSON 值排进队列，按顺序送出。队列满了就丢掉新的事件。 |

插件需要的新服务是哪个 Cloudy 版本开始支持的，`minVersion` 就写那个版本。`file` 和 `action` 设置、`permissions.network` 里的 `{setting:key}`、`qrImage`、`scanned` 和插件页的账号，是 1.5.5-preview.4 之后才有的。指纹服务最多接受 16 秒、8 到 192 kHz 的有限单声道采样，每个插件同时只算一段。

上传句柄在调用结束时失效。它指向一个最大 1 GiB 的普通音频文件。宿主在接受上传成功之前会核对文件和摘要。唯一允许的目标是 `nosup-hz1.127.net` 的 HTTPS 443 端口（清单的 network 列表里必须原样写出这个域名），只能传到私有云盘的音频存储桶，带 NOS 的 `offset`、`complete` 和 `version` 参数。允许的请求头只有 `x-nos-token`、`Content-MD5`（要和 `info` 一致）和 `Content-Type: audio/mpeg`。请求不跟随重定向、不带 Cookie、不走代理，JavaScript 只能看到状态码。上传有自己单独的通道。如果调用成功但没有实际传输（服务端已经有这个文件），进度直接显示完成。

`cloud.upload` 期间，声明了 `files` 但没声明 `upload` 的插件，可以用 `host.files.readUpload(file, offset)` 从选中的歌曲里按字节偏移读最多 256 KiB，返回 base64，读到末尾返回空字符串。句柄只在这次调用里有效。

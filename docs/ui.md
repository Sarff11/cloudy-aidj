# Cloudy's interface

How Cloudy looks and moves, for anyone adding to it. Each rule says how firm
it is:

- **Rule**: decided by the owner or kept by a test. Follow it; change it only
  when the owner asks.
- **Practice**: what the code does now. Follow it rather than adding a new
  look; tightening it into a rule is the owner's call (see "Not decided yet").

The settings have their own rules in `AGENTS.md` ("Settings rows"): one
picture to a page, of what it sets, and calm rows after it.

## Before you start

- **Rule**: build from the helpers below, not from raw colors, sizes and
  animations. A new look for something that already has one (a second kind of
  button, another pane material, a hover of its own) needs the owner's yes.
- **Rule**: check a visual or motion change on screen, not only in the code.
  When the owner says something 卡顿, they mean it trembles, jumps from one
  look to another or pauses before it settles, not that frames drop: record it
  and look frame by frame (see "Checking it").

## Color

- **Rule**: take colors from `a.pal` (`paletteFor`, `ui_kit.go`): `bg`,
  `sidebar`, `text`, `muted`, `faint`, `hairline`, `hover`, `press`, `accent`,
  `onAccent`, `cardShade`. On a pane, take them from its `paneInk`
  (`a.inkOn(onDark)`: `text`, `muted`, `faint`, `hover`, `press`, `line`).
- **Rule**: what deletes is `dangerColor` (#e5484d), whatever the accent.
- The accent is the listener's: their chosen color (`chosenAccent`, which also
  tints the window and the sidebar a little), or the cover's
  (`AccentCover`). Nothing else may set a fixed accent color. The settings'
  switches take the cover color a little greyer.
- The logo at the top of the sidebar (`side_logo.go`) takes two hues of the
  cover, at lightnesses of our own that read on the sidebar, not the accent: gray
  for a cover of no color, the icon's own colors with nothing playing. It stands
  in one row with the search field, over the pages' icons; the app's name is not
  written there.
- `onDark` means a surface that is dark whatever the theme: Now Playing, the
  desktop lyrics, the mini window. Every pane, menu and control drawn there
  takes `onDark` and white ink.
- Practice: text is `text` for what matters, `muted` for what supports it,
  `faint` for what is barely there (placeholders, the cover's note icon).
  Hover and press are the palette's veils, not a darker shade of the fill.

## Surfaces and glass

- **Rule**: everything that floats over the app (menus, popovers, dialogs,
  toasts, the settings) gets its look from `a.pane` (menus, popovers,
  toasts), `a.dialogPane` (dialogs and the settings, radius 26) or
  `a.paneGrowing` (a pane on its way to its size), in `ui_pane.go`. They all
  end in `paneSurfaceAt`, which picks liquid glass, frosted glass or plain by
  the listener's choice for that scene (`sceneMenu`, `sceneDialog`,
  `sceneBar`) and goes solid when Windows asks for less transparency
  (`settings.opaque`). Don't glaze a pane by hand.
- **Rule**: a pane's shadow is `Shadow(0, 18, 44, -12, black 0.45)`, which the
  helpers add.
- Cards on the settings' pane take `a.cardColors()`. Whether the page
  itself is glass is the listener's choice (`settings.mainGlass()`): draw
  page cards so they read on glass and on plain.
- **Rule**: a growing pane's material is the one of its final size all the
  way (`basis`), never one that changes with the size: the plugin glass blurs
  by size and below 100 DIPs turns to a lighter button material, which shows
  as shimmer and a white flash.

## Corners

- **Rule** (`TestCornersKeepToFour`): 8 for small things, 14 for cards, rows
  and covers, 20 for panes and page cards, 26 for the largest (dialogs, the
  settings). Shapes are not corners: 999 (circles, capsules), and 3, 4, 13,
  17, 36 for the few badges and half-height capsules that need them. Don't
  add to that list.

## Type

- **Practice**: use the helpers that exist for a title:
  - a page's title: `a.heading` (30, 700) or, in a header with a cover,
    30 / 800 / letter spacing -0.6;
  - a section: `a.section` (19, 700, -0.3), or `a.sectionLarge` (24) where
    the page turns on it;
  - a dialog: `dialogHeader` (20, 700, with a 12.5 line under it);
  - a settings group: 12.5, 600, `muted`.
- **Practice**: body text is 13 to 14, secondary 12 to 12.5, small print 11 to
  11.5, badges 10.5. Pick one of the sizes already in use (10.5, 11, 11.5,
  12, 12.5, 13, 13.5, 14, 15, 16); don't add a new one.
- **Practice**: weights are 400 (body), 600 (what is chosen, labels on
  buttons), 700 (titles), 800 (a page's largest title). 500 and 650 exist but
  aren't for new work.
- Words in the interface are Simplified Chinese. "…" is for what is
  under way (正在加载…) and for text cut short. An action has none, also one
  that opens something (更改位置), and neither has a field's placeholder
  (`TestActionsEndWithoutDots`).

## Space and size

- **Practice**: a page's sides are `pagePad` (40). Gaps are 4, 6, 8, 10, 12 or
  14 (with 2 for text stacked tight, 28 between groups). Inside a control,
  padding is 10 to 18 across.
- **Rule** (settings): a settings row is 48 high.
- **Practice**: a song row is 54 high, radius 14. A capsule button is 32 (in
  dialogs) or 36 (on pages) high.
- **Practice**: an icon button's hit area is its icon plus 16 (`roundButton`).
  Icons are 16 in most places, 14 inside capsules, 18 to 20 for the player's
  main buttons.

## Controls

- **Practice**, one each, reuse them:
  - an icon on its own: `iconButton` / `roundButton` (a soft circle under the
    pointer, 0.88 when pressed);
  - play and pause: `playButton` (the icons trade places on a spring);
  - a page's header has one filled capsule, its main button (播放):
    `pillButton` in the accent. What goes beside it (随机播放, 心动模式, 关注)
    is a `softPill`, the palette's `hover` veil, so that the backdrop shows
    through; never `pal.solid`, a patch on a colored one. It is a `wordPill`
    where its words go when there is no room;
  - with how many did what it does, 收藏, 评论, 分享: `socialPill` (the number
    rolls; the words show for none). 评论, 分享, an album's 下载 and ⋯ have no
    fill until the pointer is on them (`bareBase`) and stand closer
    (`headFitting.bareGap`);
  - comments: `drawComments`, the one drawer, over Now Playing and the pages;
  - a dialog's buttons: `dialogFooter` with `primaryButton` (accent),
    `dangerButton` (red) or `settingButton` for the plain one;
  - something to try again: `a.retryButton`, the arrow and the words in a
    `settingButton`, on every page and at the end of a list;
  - a choice among a few: `a.segmented` / `segmentedControl`, or
    `segmentedIcons` for icons (the capsule turns to a liquid lens as it
    slides). **Rule** (2026-11-28): there is one segmented control. Its
    track is 30 tall, the capsule inset 3, both round at the ends (999),
    colors from `segmentColors`, label colors on `motionHover`; the albums'
    list/grid switch takes the same measures and colors. Two or three
    short choices (four characters at most, no membership tag) are one,
    in the settings too (`k.pick`, `k.pickIcons`), and in a dialog (歌词
    下载's LRC / SRT); more are a value and its ⌄.
  - a value and its ⌄ in a settings row: `k.choose` / `a.valueSelect`; its
    ⌄ points down at rest and turns up while the list is open, whichever way
    that opens (decided 2026-12-29).
  - **Rule** (2026-11-29, the owner): every row of a menu has an icon, or none
    has (`TestMenusHaveIconsOrNone`); what deletes is last, in a group of its
    own, and turns red under the pointer (`danger`).
  - a menu: `menuAction` rows through `a.menuBelow` / `a.openMenu`; a song's
    menu is `songMenuLabeled`.
  - **Rule** (2026-12-31, the owner): a new playlist is named where it will
    be, in a row of the sidebar's list (`nameRow`), and one renamed from
    there on its own row; asked for from elsewhere (a song, 本周, Ctrl+N), in
    a small dialog with what goes in it (`playlistNameDialog`).
  - a text field is a `ui.TextInputBase` in the app's own shape (a capsule 40
    high in a dialog, the row itself in a list), with a soft accent ring
    while it has the focus; never the framework's own look. `fieldPill` is
    the capsule, `fieldBox` the same with corners of its own, for several
    lines.
  - a question that has to be answered: `a.confirm` from a goroutine, which
    waits, or `a.askNow`; a dialog of ours, never the system's message box.
    What loses something is a `dangerButton`.
  - the menu of a text field or of words that select comes from the
    framework through `a.textMenu` and is drawn as our own menus are; never
    the system's.
  - a color: `a.colorPicker`, for the accent and for desktop lyrics.
  - a state change to tell the listener: `a.say(what, msg)`, a toast that
    replaces the last one about the same thing.
  - **Rule** (2026-12-31, the owner): a scroll bar never lies over what it
    scrolls. A bar takes `barLane` (12) at its edge, over the content, so
    whatever scrolls keeps that clear: `barBeside` runs it in the margin of
    what holds the list, the rows where they were, and `slimBar` is the
    thinner one of small panes (menus, the queue), clear of their round
    corners (`scroll_lane.go`, `TestScrollBarsKeepOffRows`).
  - what a control does: its tooltip, not a grey line under it.
  - a list loaded a page at a time ends in `a.pageFoot`; an empty or failed
    page in `a.empty` / `a.centered`.

## Motion

The tokens are at the top of `ui_expand.go` and `motion_kit.go`. Use them.

| Token | What for |
| --- | --- |
| `motionHover` 150 ms | a hover's colors (`TestHoversTakeTheSet`) |
| `motionPress` (Snappy) | a press and its release |
| `motionFast` spring 200 ms | what follows the pointer |
| `motionPane` 280 ms | what comes over the app |
| `motionPage` 340 ms | what changes the view |
| `motionLeave` 120 ms | what goes as what replaces it comes |
| `motionLand` spring 300 ms | content arriving where its skeleton was |
| `motionSwap` spring 260 ms | one thing taking another's place (a settings category) |
| `motionFade` spring 240 ms | what only fades, when motion is lite |
| `growOpen` / `growQuick` / `growClose` | a pane growing out of what opened it, a pane a hover opens, and going back |
| `lensSlide` spring 340 ms | a liquid lens sliding |

- **Rule**: honor the three levels. `motionOff` (the listener's choice or the
  system's reduce motion): nothing moves. `motionLite`: fades only
  (`enterPose` turns a pose into a fade). `motionFull`: everything. Power
  saving and `settings.opaque` turn liquid effects off.
- **Rule**: a pane grows out of what opened it and goes back into it. Note
  the source with `a.growFrom(key, el, radius)`, or `a.pressedFrom` for a
  menu row or a chip that opens a dialog. Something opened by a shortcut
  grows from a little of itself.
- **Rule**: a press sinks what was pressed and springs back:
  `a.pressPose(el, scale)`. Round buttons 0.88, capsules 0.96, cards 0.97,
  rows 0.99.
- **Rule**: content replacing a skeleton fades in over it, a beat (40 ms)
  apart from title to buttons: `a.loadedIn(el, order)`. Grid cards come in
  one after another: `a.cardIn`.
- **Rule**: start a motion with `a.enterAfterPaint`, so a view slow to build
  doesn't lose its motion in its first frame. Move by pose (paint), never by
  layout, where you can.
- **Rule**: place a growing pane by layout (Absolute Left/Top), not by
  `Translate`: a clip under a transform is drawn on the CPU, where glass turns
  opaque white.
- **Rule**: an effect that settles (a lens falling back, a wobble) is tied to
  the distance left, so it ends with the movement rather than after it.
- **Rule**: no page Exit. The owner rejected a page switch with one (stiff);
  `pageMotion` stays as it is.
- **Rule** (2026-11-28): light turning dark, or back, in 外观 is the one
  theme change that moves: the new theme grows as a round out of the
  segment chosen until it covers the window, 460 ms, quick at first
  (`revealTheme`, `theme_reveal.go`, the root's effect, so dialogs and
  menus change with the window). The old window and the new are mixed
  pixel by pixel in one shader (`revealShader`): never draw the new over
  the old, whose light would show through the window's material and
  glass and jump as the reveal ends. 精简 crossfades in 180 ms, 关 switches.
  Nothing else (the accent, the material) gets it: the owner wanted it
  in one place.
- **Practice** (2026-11-29): a song dragged in the listener's own playlist
  (`ui_song_drag.go`) lifts onto a glass pane washed in its cover's color,
  which reaches 8 past the row by layout; the songs it passes stand aside
  (`motionLand`), their numbers counting with them, and let go it settles
  into the room they made, the pane going as it lands. There are no buttons
  for it, and no line between rows. 调整顺序 in the playlist's menu
  (`ui_order_mode.go`) turns its rows to dragging: a grip on each, a press
  chooses rather than plays.
- Liquid (the hover drops on the player bar's buttons, menus flowing out of
  a button): one material and one drop per button at any time; a menu's
  content is cut out by the growing shape, never placed whole and faded in;
  it leaves and returns through the button's edge facing it, with a neck.
  The whole story, the wrong turns and the parameters are in the owner's
  `液体UI经验.md`; read it before extending liquid to anything else.

## Checking it

- Look at both themes, a narrow window (about 1100 wide) and a wide one, Now
  Playing (`onDark`), glass off and Windows transparency off, and motion off
  and lite.
- Stills: the `NM_FRAMES` tests save PNGs (for example
  `NM_FRAMES=<dir> go test ./internal/app -run 'TestSettings(Category|Search)Frames'`).
- Motion: record the window at a high frame rate and look at it frame by
  frame for wobble, a sudden change of look, a pause at the end and
  overshoot. The debug scenes in `debug_shots.go` / `debug_zmotion.go`
  (`NM_SCENE`) slow animations down and drive them. A pixel's color
  (`GetPixel`) settles whether two materials match.
- Through the `cloudy-dev` MCP: `ui_capture` for a window, `ui_inspect` for
  bounds (trust its bounds over a capture).

## Not decided yet

These are open; ask the owner before tightening them into rules:

- A smaller type scale: ten body sizes are in use (10.5 to 16).
- A spacing scale: gaps of 1, 3, 5 and 7 appear beside the common ones.
- Scattered durations: 600 ms (14 places), 100 ms (9), 700 ms and others
  outside the tokens.
- Seven font weights are in use (300 to 800).

# legacy

The drawing engine Cloudy's views are written for: package `ui` of our fork of
MyGo from before 1.0, where a view is a function run for every frame. It was
moved here from nya-owo/mygo at `0a07874a` (MIT, see LICENSE), so that the
framework under it can follow upstream, whose 1.0 has another engine. The plan
is nya-owo/cloudy#676. Every window but the main one is on the new engine. The
main window is one of its windows too, in which this engine is an element that
fills it; this directory goes once its pages are written for the new engine.

- `ui`: views, input, layout, motion. `plugins/glass`: Liquid Glass.
- What draws them is the framework's, for both engines: its text, scenes,
  rasterizer, GPU renderers (Direct3D 11, Metal, Vulkan) and shader compiler,
  so a fix or a speedup upstream reaches every window. `plugins/glass` has the
  framework's shaders with a front for this package: when the framework's
  change, copy its `shaders_*.go` too (the tests tell).
- `internal/uigen` writes `ui/api_gen.go` (`go generate ./ui`).
- `automation`: what Cloudy's automation (`internal/app/automation.go`) reads
  and drives its windows with. The framework's own is for its new engine.
- Windows, the tray, menus and the rest of the system are the framework's,
  which is 1.0 now. `ui/window.go` puts the engine in a window of the new one,
  which paces and draws the frames; input goes to this engine as it is.
- What Cloudy uses none of is gone: `ui/chart`, `ui/editor`, `ui/markdown`,
  `ui/richtext`, and in `ui` the tables, trees, grid views, tabs, forms, date,
  time and number inputs, sidebars, toolbars, timelines and routers.

It is a module of its own, named `github.com/egoist/mygo/legacy`: Go lets only
packages under `github.com/egoist/mygo` import the framework's `internal`
ones. Its `go.mod` pins the framework at the same commit as Cloudy's, on the
branch `claude/cloudy-1.0` of nya-owo/mygo (upstream's 1.0 and a few commits of
ours): change both together.

On Linux the framework draws with GTK 4 (4.14 or later) and Vulkan, and on the
CPU where there is no Vulkan device.

Fix bugs here; new features belong in the new engine. The Test workflow runs
its tests (`cd legacy && go test ./...`) when this directory or `go.mod`
changes.

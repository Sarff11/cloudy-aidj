// The drawing engine Cloudy's views are written for: package ui of our fork
// of MyGo before 1.0, with the renderer under it. See README.md.
module github.com/egoist/mygo/legacy

go 1.27.3

require (
	github.com/ebitengine/purego v0.11.1
	github.com/egoist/mygo v0.7.1-0.20261027023711-da3657e7f86a
	github.com/go-text/typesetting v0.3.5
	golang.org/x/image v0.46.0
)

require golang.org/x/text v0.43.0 // indirect

// The same commit as in Cloudy's go.mod.
replace github.com/egoist/mygo => github.com/nya-owo/mygo v0.7.1-0.20261217214510-0a07874af585

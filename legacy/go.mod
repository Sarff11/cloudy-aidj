// The drawing engine Cloudy's views are written for: package ui of our fork
// of MyGo before 1.0, with the renderer under it. See README.md.
module github.com/egoist/mygo/legacy

go 1.27.3

require (
	github.com/egoist/mygo v1.0.0-beta.14
	golang.org/x/image v0.46.0
)

require (
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

// The same commit as in Cloudy's go.mod.
replace github.com/egoist/mygo => github.com/nya-owo/mygo v0.7.5-0.20261222103357-efb86922977e

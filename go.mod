module github.com/nya-owo/cloudy

go 1.27.3

tool github.com/egoist/mygo/cmd/mygo

require (
	github.com/MoeForge/moejs v0.1.0-alpha.11
	github.com/XiaoMengXinX/NeteaseCloudMusic-Audio-Recognize-Reverse v0.0.0-20261102202333-5d7f00f8e902
	github.com/ebitengine/purego v0.11.1
	github.com/egoist/mygo v1.0.0-beta.14
	github.com/egoist/mygo/legacy v0.0.0-00010101000000-000000000000
	github.com/hajimehoshi/go-mp3 v0.3.4
	github.com/jfreymuth/oggvorbis v1.0.6
	github.com/jfreymuth/vorbis v1.0.2
	github.com/mewkiz/flac v1.0.14
	golang.org/x/image v0.46.0
	golang.org/x/sys v0.50.0
	golang.org/x/text v0.43.0
	rsc.io/qr v0.2.0
)

require (
	github.com/ProtonMail/go-crypto v1.4.1 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/go-audio/audio v1.0.0 // indirect
	github.com/go-audio/riff v1.0.0 // indirect
	github.com/go-audio/wav v1.1.0 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/icza/bitio v1.1.0 // indirect
	github.com/kazzmir/opus-go v1.7.0 // indirect
	github.com/klauspost/compress v1.18.6 // indirect
	github.com/mewkiz/pkg v0.0.0-20250417130911-3f050ff8c56d // indirect
	github.com/mewpkg/term v0.0.0-20241026122259-37a80af23985 // indirect
	github.com/pion/opus v0.1.0 // indirect
	github.com/ulikunitz/xz v0.5.15 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/net v0.59.0 // indirect
)

replace github.com/egoist/mygo => github.com/nya-owo/mygo v0.7.5-0.20261222103357-efb86922977e

// The module is named so for Go to let it import MyGo's internal packages.
replace github.com/egoist/mygo/legacy => ./legacy

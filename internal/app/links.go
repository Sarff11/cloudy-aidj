package app

// Where listeners reach the app's author and its installers, besides
// GitHub, which many of their networks cannot reach.

// updateMirrors are the prefixes the updater fetches a release on GitHub
// through when GitHub does not answer: public GitHub proxies, measured
// reachable from China. The updates are verified with the app's key
// whatever they come through, so a proxy only carries the bytes.
var updateMirrors = []string{
	"https://gh-proxy.com/",
	"https://ghfast.top/",
}

// manualDownloadURL is intentionally cleared in this fork so update failures
// never redirect listeners to the upstream stock installer without AI DJ.
var manualDownloadURL = ""

// feedbackBilibiliUID is the author's Bilibili account, whose private
// messages feedback goes to.
var feedbackBilibiliUID int64 = 229474180

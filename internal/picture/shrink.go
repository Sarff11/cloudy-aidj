package picture

import (
	"bytes"
	"image"
	"image/jpeg"
	_ "image/png" // covers come as PNG,

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // and as WebP
)

// Shrink returns the picture b no larger than n pixels across, as a JPEG,
// as the image CDN makes NetEase's of a size, and whether it had to: b,
// already small, or not a picture it reads, stays as it is.
func Shrink(b []byte, n int) ([]byte, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || n <= 0 || cfg.Width <= n && cfg.Height <= n {
		return b, false
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return b, false
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= n && h <= n || w <= 0 || h <= 0 {
		return b, false
	}
	tw, th := n, max(1, h*n/w)
	if h > w {
		tw, th = max(1, w*n/h), n
	}
	out := image.NewRGBA(image.Rect(0, 0, tw, th))
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 90}); err != nil {
		return b, false
	}
	return buf.Bytes(), true
}

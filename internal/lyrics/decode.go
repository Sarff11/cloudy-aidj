package lyrics

import (
	"bytes"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// Decode returns the text of a lyrics file: UTF-8, UTF-16 by the mark it
// begins with, or GBK (as GB18030), which older Chinese software writes.
func Decode(b []byte) string {
	if bytes.HasPrefix(b, []byte{0xFF, 0xFE}) || bytes.HasPrefix(b, []byte{0xFE, 0xFF}) {
		if d, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(b); err == nil {
			return string(d)
		}
	}
	b = bytes.TrimPrefix(b, []byte("\uFEFF"))
	// UTF-8 with a few bytes broken, cut off say, is still UTF-8: as GBK
	// it would read as other characters throughout.
	good, bad := 0, 0
	for i := 0; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		switch {
		case r == utf8.RuneError && n == 1:
			bad++
		case n > 1:
			good++
		}
		i += n
	}
	if bad*2 > good {
		if d, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b); err == nil {
			return string(d)
		}
	}
	return string(b)
}

package lyrics

import (
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// A lyrics file reads the same in each encoding it may be saved in.
func TestDecode(t *testing.T) {
	const text = "[00:01.00]你好，世界\n[00:03.00]Beyoncé 的歌\n"
	as := func(e encoding.Encoding) []byte {
		b, err := e.NewEncoder().Bytes([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for name, b := range map[string][]byte{
		"UTF-8":           []byte(text),
		"UTF-8 with mark": []byte("\uFEFF" + text),
		"GBK":             as(simplifiedchinese.GBK),
		"GB18030":         as(simplifiedchinese.GB18030),
		"UTF-16LE":        as(unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)),
		"UTF-16BE":        as(unicode.UTF16(unicode.BigEndian, unicode.UseBOM)),
	} {
		if got := Decode(b); got != text {
			t.Errorf("%s: %q", name, got)
		}
	}
	// UTF-8 cut within a character keeps the rest.
	cut := []byte("[00:01.00]你好，世界")
	if got := FromText(Decode(cut[:len(cut)-1])); len(got) != 1 || got[0].Text[:len("你好，世")] != "你好，世" {
		t.Errorf("cut: %+v", got)
	}
}

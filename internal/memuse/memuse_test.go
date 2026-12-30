package memuse

import "testing"

// What the app takes in memory shows in what is read.
func TestReadGrows(t *testing.T) {
	was := Read()
	if was.Private == 0 || was.GoUsed == 0 {
		t.Fatalf("nothing read: %+v", was)
	}
	b := make([]byte, 64<<20)
	for i := range b {
		b[i] = 1
	}
	is := Read()
	const least = 60 << 20
	if is.Private < was.Private+least || is.Total() < was.Total()+least || is.GoUsed+is.GoFree < was.GoUsed+was.GoFree+least {
		t.Errorf("64 MB taken: %+v, then %+v", was, is)
	}
	if b[len(b)-1] != 1 {
		t.Fatal()
	}
}

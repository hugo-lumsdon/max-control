package cube

import "testing"

// Malformed wire data must return an error or a bounded result, never panic.
// Seeds run in normal CI; `go test -fuzz=FuzzWireDecoders` explores mutations.
func FuzzWireDecoders(f *testing.F) {
	for _, seed := range [][]byte{nil, {0}, {255, 1, 2, 3}, []byte("invalid base64"), make([]byte, 238)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			t.Skip()
		}
		_, _, _ = Metadata(data)
		d := Device{Address: "123456", Type: 1}
		_ = Configuration(&d, data)
		_ = Live(data, map[string]*Device{"123456": &d}, "2026-01-01T00:00:00Z")
		_, _ = Decode(string(data))
	})
}

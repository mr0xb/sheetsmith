package pdfdoc

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestSRGBProfileStructure(t *testing.T) {
	b := SRGBProfile()
	if int(binary.BigEndian.Uint32(b)) != len(b) || string(b[36:40]) != "acsp" {
		t.Fatal("bad header")
	}
	n := int(binary.BigEndian.Uint32(b[128:]))
	for i := 0; i < n; i++ {
		e := b[132+i*12:]
		off, size := int(binary.BigEndian.Uint32(e[4:])), int(binary.BigEndian.Uint32(e[8:]))
		if off%4 != 0 || off+size > len(b) {
			t.Fatalf("tag %s out of range", e[:4])
		}
	}
	if p := os.Getenv("ICC_OUT"); p != "" {
		os.WriteFile(p, b, 0o644)
	}
}

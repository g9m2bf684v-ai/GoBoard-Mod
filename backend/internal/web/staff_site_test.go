package web

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestStaffIndexAtMounts(t *testing.T) {
	p := &Pages{staff: fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<!doctype html><html><head><link rel="icon" href="/favicon.svg"><script src="/assets/index-abc.js"></script></head><body></body></html>`)},
	}}
	root, err := p.staffIndexAt("/")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(root, `/staff/assets`) || !strings.Contains(root, `src="/assets/index-abc.js"`) {
		t.Fatalf("root mount = %s", root)
	}
	custom, err := p.staffIndexAt("/dealer01")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`href="/dealer01/favicon.svg"`, `src="/dealer01/assets/index-abc.js"`} {
		if !strings.Contains(custom, want) {
			t.Fatalf("missing %q in %s", want, custom)
		}
	}
}

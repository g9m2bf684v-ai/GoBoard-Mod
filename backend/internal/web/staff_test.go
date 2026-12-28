package web

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestStaffIndexRewritesAssetsToStaffMount(t *testing.T) {
	p := &Pages{staff: fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte(`<!doctype html><html><head><link rel="icon" href="/favicon.svg"><script src="/appearance.js"></script><script type="module" src="/assets/index-abc.js"></script></head><body></body></html>`)},
	}}
	page, err := p.staffIndex()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`href="/staff/favicon.svg"`, `src="/staff/appearance.js"`, `src="/staff/assets/index-abc.js"`} {
		if !strings.Contains(page, want) {
			t.Fatalf("missing %q in %s", want, page)
		}
	}
}

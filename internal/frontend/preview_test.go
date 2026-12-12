//go:build !js

package frontend

import (
	"strings"
	"testing"
)

func TestPreview(t *testing.T) {
	if dollars(23.625) != "$23.63" || dollars(.001775) != "$0.001775" {
		t.Fatal("lost price precision")
	}
	p := Preview{Rows: [][3]string{{"<script>1</script>", "2", "3"}}}
	page := p.HTML("<!--preview-->")
	if strings.Contains(page, "<script>") || !strings.Contains(page, "&lt;script&gt;") {
		t.Fatal(page)
	}
}

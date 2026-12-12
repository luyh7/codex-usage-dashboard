//go:build !js

package frontend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIndependentDialogHistory(t *testing.T) {
	root, source, docs := t.TempDir(), t.TempDir(), t.TempDir()
	export := filepath.Join(root, "导出")
	if err := os.Mkdir(export, 0700); err != nil {
		t.Fatal(err)
	}
	c := screen{nav: navigation{dir: root}}
	if got := c.directory("export", docs); got != docs {
		t.Fatal(got)
	}
	c.rememberDirectory("export", export)
	c.rememberDirectory("source", source)
	reopened := screen{nav: navigation{dir: root}}
	if got := reopened.directory("export", docs); got != export {
		t.Fatal(got)
	}
	if got := reopened.directory("source", docs); got != source {
		t.Fatal(got)
	}
	if err := os.Remove(export); err != nil {
		t.Fatal(err)
	}
	if got := reopened.directory("export", docs); got != docs {
		t.Fatal(got)
	}
}

package model

import (
	"strings"
	"testing"
)

func TestExportFilename(t *testing.T) {
	for _, test := range []struct{ host, want string }{
		{" 研发 /Mac: Desk.. ", "cud-研发-Mac-Desk-mac-12345678.json.gz"},
		{"../...", "cud-mac-12345678.json.gz"},
		{strings.Repeat("汉", 40), "cud-" + strings.Repeat("汉", 32) + "-mac-12345678.json.gz"},
	} {
		d := Device{Host: test.host, Code: "mac-12345678"}
		if got := d.ExportFilename(false); got != test.want {
			t.Fatal(got)
		}
		if got := d.ExportFilename(true); got != "cud-shared.json.gz" {
			t.Fatal(got)
		}
	}
}

package model

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ExportFilename is shared by the native save dialog and HTTP downloads.
func (d Device) ExportFilename(redacted bool) string {
	if redacted {
		return "cud-shared.json.gz"
	}
	var name strings.Builder
	for _, r := range d.Host {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || strings.ContainsRune("-_.", r) {
			if name.Len()+utf8.RuneLen(r) > 96 {
				break
			}
			name.WriteRune(r)
		} else if name.Len() > 0 && name.Len() < 96 && !strings.HasSuffix(name.String(), "-") {
			name.WriteByte('-')
		}
	}
	label := strings.Trim(name.String(), "-_.")
	if label != "" {
		label += "-"
	}
	return "cud-" + label + d.Code + ".json.gz"
}

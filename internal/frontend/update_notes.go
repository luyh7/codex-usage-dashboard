//go:build !js

package frontend

import (
	"html"
	"regexp"
	"strings"
)

type updateNote struct {
	kind, text string
}

var (
	noteFormat = strings.NewReplacer("**", "", "`", "")
	noteBreak  = regexp.MustCompile(`(?i)<br\s*/?>`)
	noteLink   = regexp.MustCompile(`!?\[([^\]]+)\]\([^)]+\)`)
	noteTag    = regexp.MustCompile(`<[^>]*>`)
)

func cleanNote(line string) string {
	line = noteLink.ReplaceAllString(line, "$1")
	line = noteTag.ReplaceAllString(line, "")
	return strings.TrimSpace(html.UnescapeString(noteFormat.Replace(line)))
}

// The update feed contains the entire bilingual release document, including
// the installer table. Only render text, never markup or remote links.
func updateNotes(raw, lang string) []updateNote {
	var notes []updateNote
	var section, bullet string
	skip := false
	flush := func() {
		if bullet == "" {
			return
		}
		parts := noteBreak.Split(bullet, 2)
		bullet = ""
		line := parts[0]
		if lang == "en" && len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
			line = parts[1]
		}
		text := cleanNote(line)
		if text == "" {
			return
		}
		kind := section
		lower := strings.ToLower(text)
		for _, prefix := range []struct{ label, kind string }{
			{"修复", "fixed"}, {"修正", "fixed"}, {"fixed ", "fixed"}, {"fix ", "fixed"},
			{"新增", "added"}, {"添加", "added"}, {"增加", "added"}, {"added ", "added"}, {"add ", "added"},
			{"改进", "improved"}, {"优化", "improved"}, {"improved ", "improved"}, {"improve ", "improved"},
		} {
			if (kind == "" || kind == prefix.kind) && strings.HasPrefix(lower, prefix.label) && len(text) > len(prefix.label) {
				kind = prefix.kind
				text = strings.TrimSpace(text[len(prefix.label):])
				break
			}
		}
		notes = append(notes, updateNote{kind, text})
	}
	for line := range strings.SplitSeq(raw, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "##"):
			flush()
			title, _, _ := strings.Cut(strings.TrimLeft(t, "# "), "·")
			skip, section = false, ""
			switch strings.ToLower(strings.TrimSpace(title)) {
			case "下载", "安装与更新", "安装", "升级须知", "命令行", "校验", "回退", "downloads", "installation", "install & update", "upgrade notes", "cli", "checksums", "rollback":
				skip = true
			case "修复", "fixed", "fixes":
				section = "fixed"
			case "新增", "added", "new":
				section = "added"
			case "改进", "优化", "improvements", "improved":
				section = "improved"
			}
		case skip:
			continue
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "+ "):
			flush()
			bullet = t[2:]
		case bullet != "" && t != "" && (line[0] == ' ' || line[0] == '\t'):
			bullet += " " + t
		default:
			flush()
		}
	}
	flush()
	if len(notes) == 0 {
		if text := cleanNote(noteBreak.ReplaceAllString(raw, "\n")); text != "" {
			notes = append(notes, updateNote{text: text})
		}
	}
	return notes
}

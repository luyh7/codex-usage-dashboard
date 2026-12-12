//go:build !js

package frontend

import (
	"fmt"
	"html"
	"strings"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

// A read-only first paint while the interactive MyGo window is loading.
type Preview struct {
	Language, Loading string
	Cards             [][2]string
	Rows              [][3]string
}

func Initial(language string, data *Listing[Project]) Preview {
	en := language == "en"
	p := Preview{Language: language, Loading: "正在加载交互界面…"}
	names := []string{"估算费用", "总用量", "会话数", "缓存命中率"}
	if en {
		p.Loading = "Loading controls…"
		names = []string{"Estimated cost", "Total usage", "Sessions", "Cache hit rate"}
	}
	if data == nil {
		return p
	}
	s := data.Page.Summary
	for i, text := range []string{cost(s.Totals), compact(s.Usage.Total), grouped(int64(s.Count)), hit(s.Usage)} {
		p.Cards = append(p.Cards, [2]string{names[i], text})
	}
	for _, r := range data.Page.Items {
		p.Rows = append(p.Rows, [3]string{r.Label, fmt.Sprintf("%s tokens", compact(r.Usage.Total)), cost(r.Totals)})
	}
	return p
}
func previewElapsed() float32 { return 0 }
func reveal()                 {}

// Only the fixed markup below is trusted. Log names are always escaped.
func (p Preview) HTML(shell string) string {
	var body strings.Builder
	if len(p.Cards) > 0 {
		body.WriteString("<section>")
		for _, card := range p.Cards {
			fmt.Fprintf(&body, "<div>%s<b>%s</b></div>", html.EscapeString(card[0]), html.EscapeString(card[1]))
		}
		body.WriteString("</section>")
	}
	if len(p.Rows) > 0 {
		body.WriteString("<main>")
		for _, row := range p.Rows {
			fmt.Fprintf(&body, "<article><b>%s</b><span>%s</span><strong>%s</strong></article>", html.EscapeString(row[0]), html.EscapeString(row[1]), html.EscapeString(row[2]))
		}
		body.WriteString("</main>")
	}
	return strings.NewReplacer("{{.Language}}", html.EscapeString(p.Language), "{{.Loading}}", html.EscapeString(p.Loading), "<!--preview-->", body.String()).Replace(shell)
}

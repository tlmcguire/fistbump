package render

import (
	"html"
	"strings"
)

// htmlStyle is the font and accent colour of each PDF style, so the HTML file looks like the PDF and DOCX.
type htmlStyle struct{ font, accent string }

func htmlStyleFor(style string) htmlStyle {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "modern":
		return htmlStyle{"Calibri, 'Segoe UI', sans-serif", "#1D4ED8"}
	case "minimal":
		return htmlStyle{"Arial, Helvetica, sans-serif", "#374151"}
	case "compact":
		return htmlStyle{"Calibri, 'Segoe UI', sans-serif", "#111827"}
	case "executive":
		return htmlStyle{"Georgia, 'Times New Roman', serif", "#1E3A5F"}
	default:
		return htmlStyle{"Georgia, 'Times New Roman', serif", "#111827"}
	}
}

// unescapeLine undoes Escape on a line: a backslash in front of a leading #, - or * is dropped.
func unescapeLine(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, `\-`) || strings.HasPrefix(s, `\*`) || strings.HasPrefix(s, `\#`) {
		s = s[1:]
	}
	return s
}

// HTML renders resume Markdown (the same text the PDF and DOCX exports are made from) as one standalone,
// self-contained HTML page: headings, bullet lists and paragraphs, with the style's font and accent colour.
// Text is escaped, nothing is fetched (the page forbids every external load), and no script is included.
func HTML(markdown, style, title string) string {
	st := htmlStyleFor(style)
	var body strings.Builder
	inList := false
	closeList := func() {
		if inList {
			body.WriteString("</ul>\n")
			inList = false
		}
	}
	for _, raw := range strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "# "):
			closeList()
			body.WriteString("<h1>" + html.EscapeString(unescapeLine(line[2:])) + "</h1>\n")
		case strings.HasPrefix(line, "## "):
			closeList()
			body.WriteString("<h2>" + html.EscapeString(unescapeLine(line[3:])) + "</h2>\n")
		case strings.HasPrefix(line, "### "):
			closeList()
			body.WriteString("<h3>" + html.EscapeString(unescapeLine(line[4:])) + "</h3>\n")
		case strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* "):
			if !inList {
				body.WriteString("<ul>\n")
				inList = true
			}
			body.WriteString("<li>" + html.EscapeString(unescapeLine(line[2:])) + "</li>\n")
		default:
			closeList()
			text := unescapeLine(line)
			class := ""
			if strings.Contains(text, " | ") || strings.Contains(text, " · ") {
				class = ` class="meta"`
			}
			body.WriteString("<p" + class + ">" + html.EscapeString(text) + "</p>\n")
		}
	}
	closeList()
	return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">
<title>` + html.EscapeString(title) + `</title>
<style>
body { max-width: 780px; margin: 2rem auto; padding: 0 1.25rem; font-family: ` + st.font + `; color: #1f2937; line-height: 1.45; }
h1 { margin: 0 0 .25rem; font-size: 1.9rem; color: ` + st.accent + `; }
h2 { margin: 1.4rem 0 .4rem; padding-bottom: .15rem; border-bottom: 1px solid ` + st.accent + `; font-size: 1.05rem; letter-spacing: .06em; text-transform: uppercase; color: ` + st.accent + `; }
h3 { margin: .9rem 0 .1rem; font-size: 1.02rem; color: #111827; }
p { margin: 0 0 .4rem; }
p.meta { color: #4b5563; font-style: italic; }
ul { margin: 0 0 .5rem; padding-left: 1.3rem; }
li { margin: 0 0 .2rem; }
@media print { body { margin: 0; max-width: none; } }
</style>
</head>
<body>
` + body.String() + `</body>
</html>
`
}

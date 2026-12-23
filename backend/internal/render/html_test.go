package render

import (
	"regexp"
	"strings"
	"testing"
)

const sampleMD = "# Ada <Lovelace>\n\nada@example.com | London\n\n## Experience\n### Engineer, Acme & Sons\nJan 2020 to Present | Remote\n- Built things\n- Cut costs by 30%\n\\- Literal dash line\n\n## Skills\nGo, SQL\n"

func TestHTMLStructureAndEscaping(t *testing.T) {
	out := HTML(sampleMD, "modern", "Ada - Resume")
	for _, want := range []string{
		"<h1>Ada &lt;Lovelace&gt;</h1>", "<h2>Experience</h2>", "<h3>Engineer, Acme &amp; Sons</h3>",
		`<p class="meta">ada@example.com | London</p>`, "<ul>\n<li>Built things</li>\n<li>Cut costs by 30%</li>\n</ul>",
		"<p>- Literal dash line</p>", "<h2>Skills</h2>", "<p>Go, SQL</p>", "<title>Ada - Resume</title>", "#1D4ED8",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "<Lovelace>") {
		t.Error("text was not escaped")
	}
}

// The page makes no network calls: no scripts, links, images or external styles, and a CSP that forbids them.
func TestHTMLIsSelfContained(t *testing.T) {
	out := HTML(sampleMD+"\n[x](http://evil.example)\n<script>alert(1)</script>\n", "classic", "t")
	for _, bad := range []string{"<script>", "<link", "<img", "@import", "src="} {
		if strings.Contains(out, bad) {
			t.Errorf("found %q", bad)
		}
	}
	if !strings.Contains(out, "default-src 'none'") {
		t.Error("no content security policy")
	}
}

// Every line of text in the Markdown is in the HTML, so the export matches the PDF and DOCX content.
func TestHTMLKeepsAllText(t *testing.T) {
	text := regexp.MustCompile(`<[^>]+>`).ReplaceAllString(strings.SplitN(HTML(sampleMD, "classic", "t"), "<body>", 2)[1], "\n")
	for _, line := range strings.Split(sampleMD, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), `#-*\ `))
		line = strings.NewReplacer("<", "&lt;", ">", "&gt;", "&", "&amp;").Replace(line)
		if line != "" && !strings.Contains(text, line) {
			t.Errorf("line %q missing", line)
		}
	}
}

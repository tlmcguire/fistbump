package api

// The weekly digest's two documents. The HTML is self-contained (inline CSS, no scripts, no remote
// assets) and every value goes through html/template's escaping; the CSV guards every text cell against
// spreadsheet formulas with safeCSVCell. Labels come from digestLabels in the reader's language.

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"html/template"
	"strconv"
	"strings"
)

var digestLangs = []string{"en", "es", "fr", "de"}

func normalizeDigestLang(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if i := strings.IndexAny(lang, "-_"); i > 0 {
		lang = lang[:i]
	}
	for _, l := range digestLangs {
		if l == lang {
			return l
		}
	}
	return "en"
}

// digestLabels maps language -> key -> text. Every language has the same keys (a test checks it).
var digestLabels = map[string]map[string]string{
	"en": {
		"title": "Weekly review", "week": "Week", "this_week": "This week", "last_week": "Last week", "average": "4-week average", "change": "Change",
		"applied": "Applications sent", "responses": "Responses", "interviews": "Interviews", "offers": "Offers",
		"new_matches": "New matches", "tailored_resumes": "Tailored resumes", "follow_ups": "Follow-up drafts",
		"applied_to": "Applied to this week", "nothing": "Nothing this week.",
		"quiet":   "A quiet week. Rest is part of a search; nothing is owed.",
		"fresh":   "A first look. Future reviews will compare against this one.",
		"up":      "A busier week than usual. Nice rhythm.",
		"steady":  "About your usual pace.",
		"lighter": "A lighter week than usual. That is fine; pace yourself.",
		"footer":  "Made on this computer from your own data. Nothing was sent anywhere.",
		"company": "Company", "role": "Role", "date": "Date", "metric": "Measure",
	},
	"es": {
		"title": "Resumen semanal", "week": "Semana", "this_week": "Esta semana", "last_week": "Semana pasada", "average": "Media de 4 semanas", "change": "Cambio",
		"applied": "Candidaturas enviadas", "responses": "Respuestas", "interviews": "Entrevistas", "offers": "Ofertas",
		"new_matches": "Coincidencias nuevas", "tailored_resumes": "CV adaptados", "follow_ups": "Borradores de seguimiento",
		"applied_to": "Candidaturas de esta semana", "nothing": "Nada esta semana.",
		"quiet":   "Una semana tranquila. El descanso forma parte de la búsqueda; no se debe nada.",
		"fresh":   "Un primer vistazo. Los próximos resúmenes se compararán con este.",
		"up":      "Una semana más activa de lo habitual. Buen ritmo.",
		"steady":  "Más o menos tu ritmo habitual.",
		"lighter": "Una semana más ligera de lo habitual. Está bien; ve a tu ritmo.",
		"footer":  "Hecho en este ordenador con tus propios datos. No se envió nada a ninguna parte.",
		"company": "Empresa", "role": "Puesto", "date": "Fecha", "metric": "Medida",
	},
	"fr": {
		"title": "Bilan hebdomadaire", "week": "Semaine", "this_week": "Cette semaine", "last_week": "Semaine dernière", "average": "Moyenne sur 4 semaines", "change": "Évolution",
		"applied": "Candidatures envoyées", "responses": "Réponses", "interviews": "Entretiens", "offers": "Offres",
		"new_matches": "Nouvelles correspondances", "tailored_resumes": "CV adaptés", "follow_ups": "Brouillons de relance",
		"applied_to": "Candidatures de la semaine", "nothing": "Rien cette semaine.",
		"quiet":   "Une semaine calme. Le repos fait partie de la recherche ; rien n’est dû.",
		"fresh":   "Un premier aperçu. Les prochains bilans se compareront à celui-ci.",
		"up":      "Une semaine plus active que d’habitude. Beau rythme.",
		"steady":  "À peu près votre rythme habituel.",
		"lighter": "Une semaine plus légère que d’habitude. Pas de souci ; allez à votre rythme.",
		"footer":  "Réalisé sur cet ordinateur à partir de vos propres données. Rien n’a été envoyé.",
		"company": "Entreprise", "role": "Poste", "date": "Date", "metric": "Mesure",
	},
	"de": {
		"title": "Wochenrückblick", "week": "Woche", "this_week": "Diese Woche", "last_week": "Letzte Woche", "average": "4-Wochen-Schnitt", "change": "Veränderung",
		"applied": "Gesendete Bewerbungen", "responses": "Rückmeldungen", "interviews": "Gespräche", "offers": "Angebote",
		"new_matches": "Neue Treffer", "tailored_resumes": "Angepasste Lebensläufe", "follow_ups": "Nachfass-Entwürfe",
		"applied_to": "Diese Woche beworben bei", "nothing": "Diese Woche nichts.",
		"quiet":   "Eine ruhige Woche. Pausen gehören zur Suche dazu; nichts ist geschuldet.",
		"fresh":   "Ein erster Blick. Künftige Rückblicke vergleichen sich mit diesem.",
		"up":      "Eine aktivere Woche als üblich. Schöner Rhythmus.",
		"steady":  "Etwa Ihr gewohntes Tempo.",
		"lighter": "Eine ruhigere Woche als üblich. Das ist in Ordnung; nehmen Sie sich Zeit.",
		"footer":  "Auf diesem Computer aus Ihren eigenen Daten erstellt. Nichts wurde irgendwohin gesendet.",
		"company": "Firma", "role": "Stelle", "date": "Datum", "metric": "Kennzahl",
	},
}

func fmtAvg(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func fmtChange(n int) string {
	if n > 0 {
		return "+" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

type digestRow struct {
	Label, This, Last, Avg, Change string
}

// Neutral styling on purpose: soft blue and green, no red, readable printed in black and white.
const digestCSS = `body{font:16px/1.5 -apple-system,"Segoe UI",Helvetica,Arial,sans-serif;color:#1f2933;background:#f6f8fa;margin:0;padding:32px 16px}
main{max-width:720px;margin:0 auto;background:#fff;border:1px solid #d9e2ec;border-radius:12px;padding:28px 32px}
h1{font-size:24px;margin:0 0 4px}h2{font-size:16px;margin:28px 0 8px;color:#486581}
.sub{color:#627d98;margin:0 0 20px}.note{background:#eef6f3;border-left:4px solid #6bb59a;padding:12px 16px;border-radius:6px;margin:16px 0}
table{width:100%;border-collapse:collapse}th,td{text-align:left;padding:8px 6px;border-bottom:1px solid #e4e7eb}
th{font-size:13px;color:#627d98;font-weight:600}td.n,th.n{text-align:right;font-variant-numeric:tabular-nums}
ul{padding-left:20px}footer{margin-top:28px;font-size:13px;color:#627d98}
@media print{body{background:#fff;padding:0}main{border:0;padding:0}}`

var digestTemplate = template.Must(template.New("digest").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="light"><title>{{.L.title}} {{.D.Week}}</title><style>{{.CSS}}</style></head>
<body><main>
<h1>{{.L.title}}</h1>
<p class="sub">{{.L.week}} {{.D.Week}} · {{.D.Start}} – {{.D.End}}</p>
<p class="note">{{.Momentum}}</p>
<table><thead><tr><th>{{.L.metric}}</th><th class="n">{{.L.this_week}}</th><th class="n">{{.L.last_week}}</th><th class="n">{{.L.average}}</th><th class="n">{{.L.change}}</th></tr></thead><tbody>
{{range .Rows}}<tr><td>{{.Label}}</td><td class="n">{{.This}}</td><td class="n">{{.Last}}</td><td class="n">{{.Avg}}</td><td class="n">{{.Change}}</td></tr>
{{end}}</tbody></table>
<h2>{{.L.applied_to}}</h2>
{{if .D.AppliedTo}}<ul>{{range .D.AppliedTo}}<li>{{.Company}} — {{.Title}} <small>({{.Date}})</small></li>{{end}}</ul>{{else}}<p>{{.L.nothing}}</p>{{end}}
<footer>{{.L.footer}}</footer>
</main></body></html>
`))

func digestRows(d weeklyDigest, l map[string]string) []digestRow {
	cv, pv := d.Current.values(), d.Previous.values()
	rows := make([]digestRow, 0, 7)
	for k, key := range digestKeys {
		rows = append(rows, digestRow{
			Label:  l[key],
			This:   strconv.Itoa(cv[k]),
			Last:   strconv.Itoa(pv[k]),
			Avg:    fmtAvg(d.Average4[key]),
			Change: fmtChange(d.Change[key]),
		})
	}
	return rows
}

// renderDigestHTML returns one self-contained page.
func renderDigestHTML(d weeklyDigest, lang string) string {
	lang = normalizeDigestLang(lang)
	l := digestLabels[lang]
	var buf bytes.Buffer
	err := digestTemplate.Execute(&buf, map[string]any{
		"Lang": lang, "L": l, "D": d, "Rows": digestRows(d, l), "Momentum": l[d.Momentum],
		"CSS": template.CSS(digestCSS),
	})
	if err != nil {
		return fmt.Sprintf("<!DOCTYPE html><title>%s</title>", template.HTMLEscapeString(l["title"]))
	}
	return buf.String()
}

// renderDigestCSV returns the measures as a table, then the applications of the week. Text cells go
// through safeCSVCell; counts are written as plain numbers.
func renderDigestCSV(d weeklyDigest, lang string) string {
	l := digestLabels[normalizeDigestLang(lang)]
	var buf bytes.Buffer
	buf.WriteString("\uFEFF")
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	text := func(cells ...string) []string {
		out := make([]string, len(cells))
		for i, c := range cells {
			out[i] = safeCSVCell(c)
		}
		return out
	}
	_ = w.Write(text(l["week"], d.Week, d.Start, d.End))
	_ = w.Write(text(l["metric"], l["this_week"], l["last_week"], l["average"], l["change"]))
	for k, r := range digestRows(d, l) {
		// Counts are plain numbers (the change has no "+" sign), so only the label is text.
		_ = w.Write([]string{safeCSVCell(r.Label), r.This, r.Last, r.Avg, strconv.Itoa(d.Change[digestKeys[k]])})
	}
	_ = w.Write(nil)
	_ = w.Write(text(l["applied_to"]))
	_ = w.Write(text(l["company"], l["role"], l["date"]))
	for _, a := range d.AppliedTo {
		_ = w.Write(text(a.Company, a.Title, a.Date))
	}
	w.Flush()
	return buf.String()
}

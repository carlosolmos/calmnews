package web

import (
	"fmt"
	"hash/fnv"
	"html"
	"html/template"
	"regexp"
	"strings"
	"unicode"

	"calmnews/internal/storage"
)

// Story is an article prepared for the magazine front page.
type Story struct {
	*storage.Article
	Plain  string        // summary as plain text, trimmed for display
	Poster template.HTML // letter poster, set only for cover and features
}

// Section groups stories that share a feed category.
type Section struct {
	Name    string
	Stories []*Story
}

// Issue is one page of the front page, split into magazine slots.
type Issue struct {
	Cover    *Story
	Features []*Story
	Sections []Section
	Briefs   []*Story
}

var (
	tagRe   = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRe = regexp.MustCompile(`\s+`)
)

// plainText strips markup and entities from a feed summary and trims it to max runes.
func plainText(s string, max int) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := string(r[:max])
	if i := strings.LastIndex(cut, " "); i > max/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:-") + "…"
}

// hasRealSummary reports whether a summary reads as prose, not a link stub
// (Hacker News items carry only "Article URL / Comments URL / Points").
func hasRealSummary(plain string) bool {
	if len([]rune(plain)) < 60 {
		return false
	}
	if strings.Contains(plain, "Comments URL:") || strings.HasPrefix(plain, "Article URL:") {
		return false
	}
	return true
}

// BuildIssue lays out articles as a cover, up to three features, sections by
// category and a list of briefs. Every article lands in exactly one slot, in
// the order it was given.
func BuildIssue(articles []*storage.Article) Issue {
	var issue Issue
	sectionIdx := map[string]int{}

	for _, a := range articles {
		st := &Story{Article: a, Plain: plainText(a.Summary, 260)}
		if !hasRealSummary(st.Plain) {
			issue.Briefs = append(issue.Briefs, st)
			continue
		}
		switch {
		case issue.Cover == nil:
			st.Poster = Poster(a.ID, a.SourceName, 5, 600, 600)
			issue.Cover = st
		case len(issue.Features) < 3:
			if len(issue.Features) == 0 {
				st.Poster = Poster(a.ID, a.SourceName, 6, 640, 400)
			} else {
				st.Poster = Poster(a.ID, a.SourceName, 3, 400, 500)
			}
			issue.Features = append(issue.Features, st)
		default:
			name := sectionName(a.Category)
			i, ok := sectionIdx[name]
			if !ok {
				i = len(issue.Sections)
				sectionIdx[name] = i
				issue.Sections = append(issue.Sections, Section{Name: name})
			}
			issue.Sections[i].Stories = append(issue.Sections[i].Stories, st)
		}
	}
	return issue
}

func sectionName(category string) string {
	c := strings.TrimSpace(category)
	if c == "" {
		return "More"
	}
	r := []rune(c)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// Poster draws columns of large, cropped, overprinted letters taken from the
// source name, after Giovanni Pintori's Olivetti posters. Colours come from the
// theme's --p1…--p5 variables. Deterministic for a given seed.
func Poster(seed, source string, cols, w, h int) template.HTML {
	letters := posterLetters(source)
	rnd := newRand(seed + "|" + source)

	colW := float64(w) / float64(cols)
	size := colW * 2.3
	step := size * 0.6
	uid := fmt.Sprintf("p%x", fnvHash(seed))

	var defs, body strings.Builder
	k := int(rnd() * float64(len(letters)))
	for i := 0; i < cols; i++ {
		x0 := float64(i)*colW - colW*0.12
		cw := colW * 1.3
		fmt.Fprintf(&defs, `<clipPath id="%s-%d"><rect x="%.1f" y="0" width="%.1f" height="%d"/></clipPath>`, uid, i, x0, cw, h)
		color := 1 + (i+int(rnd()*2))%5
		fmt.Fprintf(&body, `<g clip-path="url(#%s-%d)" style="fill:var(--p%d);mix-blend-mode:var(--blend)">`, uid, i, color)
		for y := -rnd()*step + size*0.62; y < float64(h)+step; y += step {
			ch := letters[k%len(letters)]
			k++
			cx := x0 + cw/2 + (rnd()-0.5)*colW*0.25
			cy := y - size*0.32
			tr := ""
			switch f := rnd(); {
			case f < 0.22:
				tr = fmt.Sprintf(` transform="rotate(180 %.1f %.1f)"`, cx, cy)
			case f < 0.34:
				tr = fmt.Sprintf(` transform="rotate(90 %.1f %.1f)"`, cx, cy)
			}
			fmt.Fprintf(&body, `<text x="%.1f" y="%.1f" font-size="%.0f"%s>%s</text>`, cx, y, size, tr, html.EscapeString(string(ch)))
		}
		body.WriteString(`</g>`)
	}
	svg := fmt.Sprintf(`<svg class="poster" viewBox="0 0 %d %d" preserveAspectRatio="xMidYMid slice" aria-hidden="true" focusable="false"><defs>%s</defs><g class="poster-type" text-anchor="middle">%s</g></svg>`, w, h, defs.String(), body.String())
	return template.HTML(svg)
}

func posterLetters(source string) []rune {
	var out []rune
	for _, r := range strings.ToLower(source) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		out = []rune("calmnews")
	}
	return out
}

func fnvHash(s string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(s))
	return h.Sum32()
}

// newRand returns a small deterministic xorshift generator in [0,1).
func newRand(seed string) func() float64 {
	x := fnvHash(seed)
	if x == 0 {
		x = 2166136261
	}
	return func() float64 {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		return float64(x%10000) / 10000
	}
}

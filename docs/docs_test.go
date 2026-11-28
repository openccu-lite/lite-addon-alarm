package docs

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// Both languages have the same sections under the same anchors, and each renders with them.
func TestGuide(t *testing.T) {
	de, err := Anchors("de")
	if err != nil {
		t.Fatal(err)
	}
	en, err := Anchors("en")
	if err != nil {
		t.Fatal(err)
	}
	if len(de) == 0 || !reflect.DeepEqual(de, en) {
		t.Fatalf("anchors differ:\nde %v\nen %v", de, en)
	}
	for lang := range Languages {
		page, err := HTML(lang)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), `<html lang="`+lang+`">`) || strings.Contains(string(page), "<a id=") || !strings.Contains(string(page), `id="contents"`) {
			t.Errorf("%s: the page's language, a raw anchor or no list of chapters", lang)
		}
		src, _ := Source(lang)
		// every heading below the title has its anchor, written the way GitHub keeps it, each once;
		// and the anchors and the pictures are the only raw HTML (the page renders the guide's HTML as it is)
		seen := map[string]bool{}
		for _, line := range strings.Split(string(src), "\n") {
			if m := regexp.MustCompile(`^#{2,6} (<a id="([a-z0-9-]+)"></a>)?`).FindStringSubmatch(line); m != nil {
				if m[1] == "" {
					t.Errorf("%s: a heading without its anchor: %s", lang, line)
				} else if seen[m[2]] {
					t.Errorf("%s: the anchor %q twice", lang, m[2])
				}
				seen[m[2]] = true
			}
		}
		pictures := regexp.MustCompile(`<picture><source media="\(prefers-color-scheme: dark\)" srcset="\.\./screenshots/` + lang + `/([0-9a-z-]+\.png)"><img alt="[^"]+" src="\.\./screenshots/` + lang + `/([0-9a-z-]+\.png)"></picture>`)
		// every picture the guide shows is there, light and dark
		shown := pictures.FindAllSubmatch(src, -1)
		if len(shown) == 0 {
			t.Errorf("%s: no pictures", lang)
		}
		for _, m := range shown {
			for _, name := range []string{string(m[1]), string(m[2])} {
				if b, err := Picture(lang, name); err != nil || len(b) < 1000 {
					t.Errorf("%s: the picture %s: %v", lang, name, err)
				}
			}
		}
		prose := pictures.ReplaceAll(regexp.MustCompile("(?s)```.*?```|`[^`\n]*`").ReplaceAll(src, nil), nil)
		if html := regexp.MustCompile(`<[a-zA-Z/][^>]*>`).FindAllString(string(prose), -1); len(html) != 2*len(de) {
			t.Errorf("%s: raw HTML besides the anchors and pictures: %d tags for %d anchors", lang, len(html), len(de))
		}
		for _, a := range de {
			if !regexp.MustCompile(`<h[2-6] id="` + a + `">`).Match(page) {
				t.Errorf("%s: the anchor %q is not on its heading", lang, a)
			}
		}
		low := strings.ToLower(string(src))
		if strings.Contains(low, " box") || strings.Contains(low, "skript") {
			t.Errorf("%s: user-facing text says \"the system\" and \"Script\"", lang)
		}
		chapters, err := Chapters(lang)
		if err != nil || len(chapters) < 5 || chapters[0].Anchor != "overview" {
			t.Errorf("%s: chapters %v %v", lang, chapters, err)
		}
	}
	for _, f := range []func(string) error{
		func(l string) error { _, err := HTML(l); return err },
		func(l string) error { _, err := Anchors(l); return err },
		func(l string) error { _, err := Chapters(l); return err },
		func(l string) error { _, err := Picture(l, "dashboard.png"); return err },
	} {
		if f("fr") == nil {
			t.Error("a language without a guide")
		}
	}
	if _, err := Picture("de", "../docs.go"); err == nil {
		t.Error("a picture's name is not held to its shape")
	}
}

// The page's ?-icons link sections the guide has, and every section is linked by one.
func TestHelpTopics(t *testing.T) {
	src, err := os.ReadFile("../ui/src/help.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)TOPICS = \[(.*?)\]`).FindSubmatch(src)
	if list == nil {
		t.Fatal("no TOPICS in ui/src/help.ts")
	}
	var topics []string
	for _, m := range regexp.MustCompile(`'([a-z0-9-]+)'`).FindAllSubmatch(list[1], -1) {
		topics = append(topics, string(m[1]))
	}
	anchors, _ := Anchors("en")
	have := map[string]bool{}
	for _, a := range anchors {
		have[a] = true
	}
	want := map[string]bool{}
	for _, topic := range topics {
		want[topic] = true
		if !have[topic] {
			t.Errorf("the page links the section %q, which the guide does not have", topic)
		}
	}
	for _, a := range anchors {
		if !want[a] {
			t.Errorf("the guide's section %q is not among the page's topics", a)
		}
	}
}

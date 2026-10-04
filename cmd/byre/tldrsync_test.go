package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestHowDoITldrsMatchSite is PLACEMENT.md P6's enforcement arm for the "How do I...?"
// index: the README keeps a SUBSET of the cookbook's entries (the
// show-off slots), each question plus its tldr VERBATIM. Character-for-
// character identity is the rot control -- a paraphrase drifts silently,
// an exact copy is diffable. The cookbook may carry entries the README
// doesn't; every README entry must exist in the cookbook with an
// identical tldr.
func TestHowDoITldrsMatchSite(t *testing.T) {
	readme := readFileT(t, "../../README.md")
	files, err := filepath.Glob("../../site/content/docs/how-do-i/*.md")
	if err != nil || len(files) == 0 {
		t.Fatalf("globbing cookbook pages: %v (%d files)", err, len(files))
	}
	sort.Strings(files)
	var cookbook strings.Builder
	for _, f := range files {
		cookbook.WriteString(readFileT(t, f))
		cookbook.WriteString("\n")
	}

	got := readmeIndexPairs(readme)
	want := cookbookPairs(cookbook.String())

	if len(got) == 0 || len(want) == 0 {
		t.Fatalf("extracted %d README pairs and %d cookbook pairs -- extraction broke, fix the test", len(got), len(want))
	}
	if len(got) > len(want) {
		t.Errorf("README index has %d entries but the cookbook only %d -- an index entry without its recipe", len(got), len(want))
	}
	tldrs := map[string]string{}
	for _, p := range want {
		if _, dup := tldrs[p[0]]; dup {
			t.Errorf("cookbook question %q appears twice", p[0])
		}
		tldrs[p[0]] = p[1]
	}
	for _, p := range got {
		cb, ok := tldrs[p[0]]
		if !ok {
			t.Errorf("README index entry %q has no cookbook recipe (question must match the cookbook heading exactly)", p[0])
			continue
		}
		if p[1] != cb {
			t.Errorf("entry %q: tldr not verbatim\nREADME:   %q\ncookbook: %q", p[0], p[1], cb)
		}
	}
}

func readFileT(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(b)
}

// readmeIndexPairs parses the README's "How do I...?" index: bold question
// lines, each followed by a tldr paragraph that ends at the ([recipe]...)
// link line.
func readmeIndexPairs(readme string) [][2]string {
	_, section, ok := strings.Cut(readme, "\n## How do I...?\n")
	if !ok {
		return nil
	}
	if next := strings.Index(section, "\n## "); next >= 0 {
		section = section[:next]
	}
	var pairs [][2]string
	q := regexp.MustCompile(`(?m)^\*\*(.+\?)\*\*\n((?:.+\n)+?)\(\[recipe\]`)
	for _, m := range q.FindAllStringSubmatch(section, -1) {
		// Only the paragraph-final newline comes off: interior trailing
		// spaces (markdown hard breaks) must count as drift.
		pairs = append(pairs, [2]string{m[1], strings.TrimSuffix(m[2], "\n")})
	}
	return pairs
}

// cookbookPairs parses the cookbook's group pages (concatenated): each ##
// heading ending in "?" is a question, and its first paragraph must be
// the tldr.
func cookbookPairs(cookbook string) [][2]string {
	var pairs [][2]string
	blocks := strings.Split(cookbook, "\n## ")[1:]
	for _, blk := range blocks {
		heading, rest, ok := strings.Cut(blk, "\n\n")
		if !ok || !strings.HasSuffix(heading, "?") {
			continue
		}
		para := rest
		if end := strings.Index(para, "\n\n"); end >= 0 {
			para = para[:end]
		}
		// Compare raw -- trailing spaces (markdown hard breaks) and any
		// HTML-escaping a tldr would need are drift, not noise.
		pairs = append(pairs, [2]string{heading, para})
	}
	return pairs
}

// TestHowDoIIndexListsEveryRecipe keeps the cookbook's index page in step
// with its recipe pages: every recipe question appears in the index,
// linked to its own page, and the index lists nothing that has no recipe.
// The index is hand-written, and a recipe added without its index line is
// a recipe readers browsing the cookbook never find.
func TestHowDoIIndexListsEveryRecipe(t *testing.T) {
	index := readFileT(t, "../../site/content/docs/how-do-i/_index.md")
	files, err := filepath.Glob("../../site/content/docs/how-do-i/*.md")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]string{} // question -> page slug it links to
	link := regexp.MustCompile(`(?m)^- \[(.+\?)\]\(/docs/how-do-i/([a-z-]+)/#[^)]*\)$`)
	for _, m := range link.FindAllStringSubmatch(index, -1) {
		listed[m[1]] = m[2]
	}
	if len(listed) == 0 {
		t.Fatal("found no recipe links in the index -- extraction broke, fix the test")
	}
	recipes := map[string]bool{}
	for _, f := range files {
		page := strings.TrimSuffix(filepath.Base(f), ".md")
		if page == "_index" {
			continue
		}
		for _, p := range cookbookPairs(readFileT(t, f)) {
			recipes[p[0]] = true
			got, ok := listed[p[0]]
			switch {
			case !ok:
				t.Errorf("recipe %q (%s.md) is missing from the cookbook index", p[0], page)
			case got != page:
				t.Errorf("index links %q to page %q, but the recipe is on %q", p[0], got, page)
			}
		}
	}
	for q := range listed {
		if !recipes[q] {
			t.Errorf("index lists %q, which no recipe page answers", q)
		}
	}
}

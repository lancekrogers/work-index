package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/lancekrogers/work-index/internal/config"
	"github.com/lancekrogers/work-index/internal/github"
)

func testRepos() ([]github.Repo, *config.Curation) {
	repo := func(name, desc string, fork bool) github.Repo {
		return github.Repo{Org: "me", Name: name, URL: "https://github.com/me/" + name, Description: desc, Language: "Go", Created: "2026-01-01", IsFork: fork}
	}
	repos := []github.Repo{
		repo("sorted", "A sorted project", false), repo("fresh", "Nobody sorted this yet", false),
		repo("hidden", "Excluded", false), repo("later", "On the todo list", false),
		repo("blank", "", false), repo("forked", "Someone else's", true),
	}
	return repos, &config.Curation{
		Excluded: []string{"me/hidden"}, Todo: []string{"me/later"},
		Catalog: map[string]*config.CatalogEntry{"me/sorted": {Category: "ai"}},
	}
}

func TestNewReposShowUpUnsorted(t *testing.T) {
	got := map[string]string{}
	for _, p := range MergeProjects(testRepos()) {
		got[p.Name] = strings.Join(p.Categories, ",")
	}
	if len(got) != 2 || got["sorted"] != "ai" || got["fresh"] != UnsortedCategory {
		t.Fatalf("got %v, want sorted in ai and fresh in %s only", got, UnsortedCategory)
	}
}

func TestReadmeCards(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	projects := MergeProjects(testRepos())
	if err := RenderREADME(path, projects, []config.FeaturedProject{{ID: "me/sorted", Title: "A & B", Image: "a.jpg", Line: "x < y"}}); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"A &amp; B", "x &lt; y", "[fresh](https://github.com/me/fresh)", "categories/new.md"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("README is missing %q", want)
		}
	}
	if err := RenderREADME(path, projects, []config.FeaturedProject{{ID: "me/hidden"}}); err == nil {
		t.Error("a featured project that is not listed should be an error")
	}
}

// lancekrogers.com reads its summaries from these table rows.
func TestCategoryRowsKeepTheWebsiteFormat(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "new.md"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	projects := MergeProjects(testRepos())
	if err := RenderCategories(dir, projects); err != nil {
		t.Fatal(err)
	}
	row := regexp.MustCompile(`(?m)^\| \[[^\]]+\]\((https://github\.com/[^)]+)\) \|[^|]*\|[^|]*\| (.+?) \|$`)
	out, err := os.ReadFile(filepath.Join(dir, "ai.md"))
	if err != nil {
		t.Fatal(err)
	}
	if m := row.FindStringSubmatch(string(out)); m == nil || m[2] != "A sorted project" {
		t.Fatalf("row did not match: %q", out)
	}
	if err := RenderCategories(dir, projects[:0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.md")); !os.IsNotExist(err) {
		t.Error("an empty New page should be removed")
	}
}

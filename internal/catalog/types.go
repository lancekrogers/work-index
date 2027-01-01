package catalog

import (
	"fmt"
	"os"
	"sort"

	"github.com/lancekrogers/work-index/internal/config"
	"github.com/lancekrogers/work-index/internal/github"
	"gopkg.in/yaml.v3"
)

// Project is a merged view: GitHub data + curation editorial metadata.
type Project struct {
	Name         string `yaml:"name"`
	Org          string `yaml:"org"`
	URL          string `yaml:"url"`
	Description  string `yaml:"description"`
	Language     string `yaml:"language"`
	Stars        int    `yaml:"stars"`
	Created      string `yaml:"created"`
	Pushed       string `yaml:"pushed"`
	Fork         bool   `yaml:"fork"`
	OwnerCommits *int   `yaml:"owner_commits,omitempty"`

	// Editorial (from curation.yaml catalog).
	Categories   []string `yaml:"categories"`
	Summary      string   `yaml:"summary,omitempty"`
	WhyItMatters string   `yaml:"why_it_matters,omitempty"`
	Status       string   `yaml:"status,omitempty"`
	Priority     int      `yaml:"priority,omitempty"`
}

// ID returns org/name.
func (p *Project) ID() string {
	return p.Org + "/" + p.Name
}

// DisplaySummary returns the summary if set, otherwise the GitHub description.
func (p *Project) DisplaySummary() string {
	if p.Summary != "" {
		return p.Summary
	}
	return p.Description
}

// Category holds the rendered list of projects for a category page.
type Category struct {
	Slug     string
	Title    string
	Desc     string
	Blurb    string
	Content  string // optional hand-written content from categories/<slug>.content.md
	Projects []Project
}

// RawFile is the on-disk format of repos-raw.yaml.
type RawFile struct {
	Repos []github.Repo `yaml:"repos"`
}

// UnsortedCategory holds new repos that are not in curation.yaml yet.
const UnsortedCategory = "new"

// MergeProjects takes raw repos and curation data, returns the projects to list.
func MergeProjects(repos []github.Repo, cur *config.Curation) []Project {
	var projects []Project

	for _, r := range repos {
		id := r.ID()
		entry := cur.CatalogEntryFor(id)
		if entry == nil {
			// A repo nobody has sorted yet still shows up, in its own category.
			// Forks and repos without a description wait until someone adds them.
			if cur.ComputeStatus(id) != "unreviewed" || r.IsFork || r.Description == "" {
				continue
			}
			entry = &config.CatalogEntry{Category: UnsortedCategory}
		}

		p := Project{
			Name:         r.Name,
			Org:          r.Org,
			URL:          r.URL,
			Description:  r.Description,
			Language:     r.Language,
			Stars:        r.Stars,
			Created:      r.Created,
			Pushed:       r.Pushed,
			Fork:         r.IsFork,
			OwnerCommits: r.OwnerCommits,
			Categories:   entry.ResolvedCategories(),
			Status:       entry.Status,
		}

		if entry.Summary != "" {
			p.Summary = entry.Summary
		}
		if entry.WhyItMatters != "" {
			p.WhyItMatters = entry.WhyItMatters
		}
		p.Priority = entry.Priority

		projects = append(projects, p)
	}

	// Sort by priority descending, then created date descending.
	sort.Slice(projects, func(i, j int) bool {
		if projects[i].Priority != projects[j].Priority {
			return projects[i].Priority > projects[j].Priority
		}
		return projects[i].Created > projects[j].Created
	})

	return projects
}

// GroupByCategory groups projects into categories.
func GroupByCategory(projects []Project, categories map[string]CategoryMeta) []Category {
	groups := make(map[string][]Project)
	for _, p := range projects {
		for _, cat := range p.Categories {
			groups[cat] = append(groups[cat], p)
		}
	}

	var result []Category
	for slug, meta := range categories {
		cat := Category{
			Slug:     slug,
			Title:    meta.Title,
			Desc:     meta.Desc,
			Blurb:    meta.Blurb,
			Projects: groups[slug],
		}
		result = append(result, cat)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Title < result[j].Title
	})

	return result
}

// CategoryMeta holds display metadata for a category.
type CategoryMeta struct {
	Title string
	Desc  string
	Blurb string // short phrase for the README table
}

// WriteRawFile writes repos-raw.yaml.
func WriteRawFile(path string, repos []github.Repo, cur *config.Curation, timestamp string) error {
	type rawEntry struct {
		Name         string `yaml:"name"`
		Org          string `yaml:"org"`
		URL          string `yaml:"url"`
		Description  string `yaml:"description"`
		Language     string `yaml:"language"`
		Stars        int    `yaml:"stars"`
		Created      string `yaml:"created"`
		Pushed       string `yaml:"pushed"`
		Fork         bool   `yaml:"fork"`
		OwnerCommits *int   `yaml:"owner_commits,omitempty"`
		Status       string `yaml:"status"`
	}

	entries := make([]rawEntry, 0, len(repos))
	for _, r := range repos {
		entries = append(entries, rawEntry{
			Name:         r.Name,
			Org:          r.Org,
			URL:          r.URL,
			Description:  r.Description,
			Language:     r.Language,
			Stars:        r.Stars,
			Created:      r.Created,
			Pushed:       r.Pushed,
			Fork:         r.IsFork,
			OwnerCommits: r.OwnerCommits,
			Status:       cur.ComputeStatus(r.ID()),
		})
	}

	type rawFile struct {
		Repos []rawEntry `yaml:"repos"`
	}

	header := fmt.Sprintf("# Auto-generated by `workindex sync`. DO NOT edit by hand.\n# Last synced: %s\n\n", timestamp)

	data, err := yaml.Marshal(rawFile{Repos: entries})
	if err != nil {
		return fmt.Errorf("marshal repos-raw: %w", err)
	}

	return os.WriteFile(path, append([]byte(header), data...), 0644)
}

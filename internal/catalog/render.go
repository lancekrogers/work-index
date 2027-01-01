package catalog

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/lancekrogers/work-index/internal/config"
)

// DefaultCategories returns the canonical category metadata.
var DefaultCategories = map[string]CategoryMeta{
	"ai":                 {Title: "AI", Desc: "AI/LLM tools, agent frameworks, inference infrastructure, and prompt engineering.", Blurb: "Agent runtimes, SDKs, voice"},
	"backend-infra":      {Title: "Backend & Infrastructure", Desc: "APIs, microservices, databases, cloud infrastructure, and the systems that hold everything together.", Blurb: "APIs, services, infra"},
	"blockchain-fintech": {Title: "Blockchain & Fintech", Desc: "Smart contracts, DeFi protocols, fintech platforms, and web3 tooling.", Blurb: "Contracts, DeFi, prior fintech"},
	"devtools":           {Title: "Developer Tools", Desc: "CLIs, developer productivity tools, workflow automation, and build systems.", Blurb: "CLIs, scaffolding, editor tooling"},
	"vim-plugins":        {Title: "Vim & Neovim Plugins", Desc: "Editor plugins for Vim and Neovim.", Blurb: "Editor plugins"},
	"festival-campaigns": {Title: "Festival Camp Workspaces", Desc: "Public Camp workspaces showing the Festival methodology in action.", Blurb: "Explore, design, and execution records"},
	"music":              {Title: "Music & Audio", Desc: "Samplers, synthesizers and audio tools.", Blurb: "Samplers, synths, local song models"},
	UnsortedCategory:     {Title: "New", Desc: "Recent projects that are not sorted into a category yet.", Blurb: "Not sorted yet"},
	"experiments":        {Title: "Experiments & Research", Desc: "Prototypes, explorations, and learning exercises.", Blurb: "Prototypes and research"},
}

const categoryTmpl = `# {{ .Title }}

{{ .Desc }}

---

## Projects

| Project | Stack | Created | Summary |
|---------|-------|---------|---------|
{{- range .Projects }}
| [{{ .Name }}]({{ .URL }}) | {{ .Language }} | {{ .Created }} | {{ displaySummary . }} |
{{- end }}
{{- if not .Projects }}
| *No projects yet* | | | |
{{- end }}

---
{{ if .Content }}

{{ .Content }}

---
{{ end }}
*{{ len .Projects }} projects in this category. [Back to catalog](../README.md).*
`

var funcMap = template.FuncMap{
	"displaySummary": func(p Project) string {
		s := p.DisplaySummary()
		// Collapse newlines (YAML block scalars leave them).
		s = strings.Join(strings.Fields(s), " ")
		// Escape pipes for markdown table.
		s = strings.ReplaceAll(s, "|", "\\|")
		return s
	},
}

// RenderCategories writes category .md files from projects.
func RenderCategories(categoriesDir string, projects []Project) error {
	cats := GroupByCategory(projects, DefaultCategories)

	tmpl, err := template.New("category").Funcs(funcMap).Parse(categoryTmpl)
	if err != nil {
		return fmt.Errorf("parse category template: %w", err)
	}

	for i := range cats {
		// Load optional hand-written content from <slug>.content.md.
		// This file is never overwritten by the generator.
		contentPath := filepath.Join(categoriesDir, cats[i].Slug+".content.md")
		if data, err := os.ReadFile(contentPath); err == nil {
			cats[i].Content = strings.TrimSpace(string(data))
		}

		path := filepath.Join(categoriesDir, cats[i].Slug+".md")
		if cats[i].Slug == UnsortedCategory && len(cats[i].Projects) == 0 {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove %s: %w", path, err)
			}
			continue
		}
		f, err := os.Create(path)
		if err != nil {
			return fmt.Errorf("create %s: %w", path, err)
		}

		if err := tmpl.Execute(f, cats[i]); err != nil {
			f.Close()
			return fmt.Errorf("render %s: %w", cats[i].Slug, err)
		}
		f.Close()
	}

	return nil
}

const newestCount = 6

// RenderREADME writes the top-level README: picture cards, the newest projects, then every category.
func RenderREADME(path string, projects []Project, featured []config.FeaturedProject) error {
	var sb strings.Builder
	sb.WriteString("# Lance Rogers\n\n")
	sb.WriteString("I build developer tools, AI agents and the systems under them, mostly in Go, Rust and Python.\n\n")
	sb.WriteString("[Website](https://lancekrogers.com) · [Videos](https://www.youtube.com/@LKRBuilds) · [LinkedIn](https://linkedin.com/in/lancekrogers)\n\n")

	sb.WriteString("## Start here\n\n")
	byID := make(map[string]Project, len(projects))
	for _, p := range projects {
		byID[p.ID()] = p
	}
	shown := make(map[string]bool, len(featured))
	sb.WriteString("<table>\n")
	for i, f := range featured {
		p, ok := byID[f.ID]
		if !ok {
			return fmt.Errorf("featured project %s is not in the catalog", f.ID)
		}
		if i%2 == 0 {
			sb.WriteString("<tr>\n")
		}
		tech := f.Tech
		if tech == "" {
			tech = p.Language
		}
		shown[f.ID] = true
		title := html.EscapeString(f.Title)
		fmt.Fprintf(&sb, "<td width=\"50%%\" valign=\"top\">\n<a href=\"%s\"><img src=\"%s\" alt=\"%s\" width=\"100%%\"></a>\n<h3><a href=\"%s\">%s</a></h3>\n%s<br><sub>%s</sub>\n</td>\n",
			p.URL, f.Image, title, p.URL, title, html.EscapeString(f.Line), html.EscapeString(tech))
		if i%2 == 1 || i == len(featured)-1 {
			sb.WriteString("</tr>\n")
		}
	}
	sb.WriteString("</table>\n\n")

	var newest []Project
	for _, p := range projects {
		if !shown[p.ID()] {
			newest = append(newest, p)
		}
	}
	sort.SliceStable(newest, func(i, j int) bool { return newest[i].Created > newest[j].Created })
	sb.WriteString("## Newest\n\n")
	for _, p := range newest[:min(newestCount, len(newest))] {
		fmt.Fprintf(&sb, "- **[%s](%s)**: %s\n", p.Name, p.URL, strings.Join(strings.Fields(p.DisplaySummary()), " "))
	}

	sb.WriteString("\n## Everything\n\n")
	sb.WriteString("| Category | What's in it | Projects |\n")
	sb.WriteString("|----------|--------------|----------|\n")
	for _, cat := range GroupByCategory(projects, DefaultCategories) {
		if len(cat.Projects) == 0 {
			continue
		}
		fmt.Fprintf(&sb, "| [%s](categories/%s.md) | %s | %d |\n", cat.Title, cat.Slug, cat.Blurb, len(cat.Projects))
	}
	sb.WriteString("\nOr [search all of them](https://lancekrogers.com/projects.html) on my website.\n\n")
	sb.WriteString("<sub>This page updates itself every week. The cards are set in [curation.yaml](config/curation.yaml).</sub>\n")

	return os.WriteFile(path, []byte(sb.String()), 0644)
}

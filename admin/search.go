package admin

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// searchPerResource is how many hits global search shows per resource.
const searchPerResource = 5

type searchHit struct {
	ID       any    `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Image    string `json:"image,omitempty"`
}

type searchGroup struct {
	Slug  string      `json:"slug"`
	Total int         `json:"total"`
	Hits  []searchHit `json:"hits"`
}

// search answers GET {path}/api/search?q=: the best few matches of every
// visible, searchable resource, through each resource's own list search,
// so scopes and permissions apply as they do on its page.
func (p *Panel) search(r *web.Request) *web.Response {
	term := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []searchGroup{}
	if len([]rune(term)) < 2 {
		return lg.JSON(map[string]any{"groups": out})
	}
	for _, res := range p.visible(r) {
		meta, table := metaFor(r, res), tableFor(r, res)
		if len(searchColumns(table, meta)) == 0 {
			continue
		}
		page, err := res.list(r, res, listQuery{Page: 1, PerPage: searchPerResource, Search: term, Sort: meta.DefaultSort}, table, meta)
		if err != nil {
			return web.Fail(err)
		}
		if page.Total == 0 {
			continue
		}
		labels, err := p.relationLabels(r, res, table, page.Data)
		if err != nil {
			return web.Fail(err)
		}
		labels = p.imageURLs(r, res, table, page.Data, labels)

		group := searchGroup{Slug: meta.Slug, Total: page.Total}
		for _, row := range page.Data {
			group.Hits = append(group.Hits, hitOf(r, table, row, labels))
		}
		out = append(out, group)
	}
	return lg.JSON(map[string]any{"groups": out})
}

// hitOf names a row by its first text column, describes it by its first
// relation and its second text column ("Volkswagen · 2021", so that four
// Golfs can be told apart), and shows its first image. An empty text is
// passed over.
func hitOf(ctx context.Context, table []def.Column, row map[string]any, labels map[string]map[string]string) searchHit {
	hit := searchHit{ID: row["id"]}
	var texts []string
	for _, c := range table {
		v := row[c.Name]
		if v == nil {
			continue
		}
		switch c.Type {
		case "text":
			if text := displayText(ctx, v); strings.TrimSpace(text) != "" {
				texts = append(texts, text)
			}
		case "relation":
			if hit.Subtitle == "" {
				hit.Subtitle = labels[c.Name][fmt.Sprint(v)]
			}
		case "image":
			if hit.Image == "" {
				hit.Image = labels[c.Name][fmt.Sprint(v)]
			}
		}
	}
	if len(texts) > 0 {
		hit.Title = texts[0]
	} else {
		hit.Title = fmt.Sprintf("#%v", row["id"])
	}
	if len(texts) > 1 {
		if hit.Subtitle == "" {
			hit.Subtitle = texts[1]
		} else {
			hit.Subtitle += " · " + texts[1]
		}
	}
	return hit
}

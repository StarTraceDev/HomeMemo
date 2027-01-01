// 分组时间线与检索结果。Timeline groups and search results.

package database

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/StarTraceDev/HomeMemo/internal/search"
	"github.com/StarTraceDev/HomeMemo/internal/story"
	"github.com/StarTraceDev/HomeMemo/internal/timeline"
)

func personExists(ctx context.Context, q reader, archive, id string) (bool, error) {
	var ok bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM person WHERE archive_id=? AND id=?)", archive, id).Scan(&ok)
	return ok, err
}

func linkedTo(e story.Entry, person string) bool {
	return e.Narrator == person || slices.Contains(e.People, person)
}

func ftsMatches(ctx context.Context, q reader, kind, scope, match string) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT item_id FROM search_fts WHERE search_fts MATCH ? AND kind=? AND scope_id=?`, match, kind, scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func summaries(entries []story.Entry) ([]timeline.Story, error) {
	out := make([]timeline.Story, 0, len(entries))
	for _, e := range entries {
		s, err := timeline.FromEntry(e)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func withoutTag(stories []timeline.Story, tag string) []timeline.Story {
	if tag == "" {
		return stories
	}
	out := make([]timeline.Story, 0, len(stories))
	for _, s := range stories {
		if slices.Contains(s.Tags, tag) {
			out = append(out, s)
		}
	}
	return out
}

// Timeline 仅使用当前管理员拥有的故事，按起始年分组并保留日期原文与精度。
func (d *DB) Timeline(ctx context.Context, archive, owner, scope, person string) (timeline.View, error) {
	empty := timeline.View{Groups: []timeline.Group{}, Unknown: []timeline.Story{}, Tags: []timeline.TagCount{}}
	if !timeline.ValidScope(scope) {
		return empty, timeline.ErrQuery
	}
	lib, err := d.Stories(ctx, archive, owner)
	if err != nil {
		return empty, err
	}
	entries := lib.Stories
	if scope == "person" {
		ok, err := personExists(ctx, d.sql, archive, person)
		if err != nil {
			return empty, err
		}
		if !ok {
			return empty, timeline.ErrQuery
		}
		entries = slices.DeleteFunc(slices.Clone(entries), func(e story.Entry) bool { return !linkedTo(e, person) })
	}
	items, err := summaries(entries)
	if err != nil {
		return empty, err
	}
	return timeline.BuildView(items), nil
}

func (d *DB) peopleByIDs(ctx context.Context, archive string, ids map[string]bool) ([]timeline.Person, error) {
	rows, err := d.sql.QueryContext(ctx, "SELECT id,name,aliases FROM person WHERE archive_id=? ORDER BY name,id", archive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []timeline.Person{}
	for rows.Next() {
		var p timeline.Person
		var aliases string
		if err := rows.Scan(&p.ID, &p.Name, &aliases); err != nil {
			return nil, err
		}
		if !ids[p.ID] {
			continue
		}
		if err := json.Unmarshal([]byte(aliases), &p.Aliases); err != nil {
			return nil, err
		}
		if p.Aliases == nil {
			p.Aliases = []string{}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Search 在管理员可读的故事与人物中按文字、标签和人物组合过滤。
// 故事命中包括正文/标题/地点/标签，以及关联人物姓名或别名的命中。
func (d *DB) Search(ctx context.Context, archive, owner string, q timeline.Query) (timeline.Results, error) {
	out := timeline.Results{People: []timeline.Person{}, Stories: []timeline.Story{}, Tags: []timeline.TagCount{}}
	if err := q.Normalize(); err != nil {
		return out, err
	}
	lib, err := d.Stories(ctx, archive, owner)
	if err != nil {
		return out, err
	}
	entries := lib.Stories
	if q.Person != "" {
		ok, err := personExists(ctx, d.sql, archive, q.Person)
		if err != nil {
			return out, err
		}
		if !ok {
			return out, timeline.ErrQuery
		}
		entries = slices.DeleteFunc(slices.Clone(entries), func(e story.Entry) bool { return !linkedTo(e, q.Person) })
	}
	var storyMatches, peopleMatches map[string]bool
	if q.Text != "" {
		expr, ok := search.Match(q.Text)
		if !ok {
			return out, nil
		}
		storyMatches, err = ftsMatches(ctx, d.sql, "story", archive, expr)
		if err != nil {
			return out, err
		}
		peopleMatches, err = ftsMatches(ctx, d.sql, "person", archive, expr)
		if err != nil {
			return out, err
		}
		// 按姓名或称谓检索时，关联到该人物的故事也进入结果。
		for _, e := range lib.Stories {
			if e.Narrator != "" && peopleMatches[e.Narrator] || slices.ContainsFunc(e.People, func(id string) bool { return peopleMatches[id] }) {
				storyMatches[e.ID] = true
			}
		}
		entries = slices.DeleteFunc(slices.Clone(entries), func(e story.Entry) bool { return !storyMatches[e.ID] })
	}
	items, err := summaries(entries)
	if err != nil {
		return out, err
	}
	// 标签计数按当前人物与文字过滤后的可见故事统计，不随所选标签收缩。
	out.Tags = timeline.TagCounts(items)
	items = withoutTag(items, q.Tag)
	timeline.OrderStories(items)
	out.Stories = items
	out.Total = len(items)
	if q.Text != "" && q.Person == "" && len(peopleMatches) > 0 {
		out.People, err = d.peopleByIDs(ctx, archive, peopleMatches)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// SharedTimeline 只返回成员获准查看的故事；成员没有人物目录，不接受人物范围。
func (d *DB) SharedTimeline(ctx context.Context, viewer, scope, person string) (timeline.View, error) {
	empty := timeline.View{Groups: []timeline.Group{}, Unknown: []timeline.Story{}, Tags: []timeline.TagCount{}}
	if scope != "family" || person != "" {
		return empty, timeline.ErrQuery
	}
	lib, err := d.Shared(ctx, viewer)
	if err != nil {
		return empty, err
	}
	items, err := summaries(lib.Stories)
	if err != nil {
		return empty, err
	}
	return timeline.BuildView(items), nil
}

// SharedSearch 只在当前成员获准的故事中检索，不返回人物索引，撤权后即时重新计算。
func (d *DB) SharedSearch(ctx context.Context, viewer string, q timeline.Query) (timeline.Results, error) {
	out := timeline.Results{People: []timeline.Person{}, Stories: []timeline.Story{}, Tags: []timeline.TagCount{}}
	if err := q.Normalize(); err != nil {
		return out, err
	}
	if q.Person != "" {
		return out, timeline.ErrQuery
	}
	account, _, err := d.view(ctx, viewer)
	if err != nil {
		return out, err
	}
	lib, err := d.Shared(ctx, viewer)
	if err != nil {
		return out, err
	}
	entries := lib.Stories
	if q.Text != "" {
		expr, ok := search.Match(q.Text)
		if !ok {
			return out, nil
		}
		storyMatches, err := ftsMatches(ctx, d.sql, "story", account.ArchiveID, expr)
		if err != nil {
			return out, err
		}
		entries = slices.DeleteFunc(slices.Clone(entries), func(e story.Entry) bool { return !storyMatches[e.ID] })
	}
	items, err := summaries(entries)
	if err != nil {
		return out, err
	}
	out.Tags = timeline.TagCounts(items)
	items = withoutTag(items, q.Tag)
	timeline.OrderStories(items)
	out.Stories = items
	out.Total = len(items)
	return out, nil
}

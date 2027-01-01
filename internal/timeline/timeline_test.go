// 分组时间线与检索结果测试。Timeline groups and search results tests.

package timeline

import (
	"errors"
	"slices"
	"testing"

	"github.com/StarTraceDev/HomeMemo/internal/story"
)

func TestBuildViewKeepsPrecisionAndSeparatesUnknown(t *testing.T) {
	stories := []Story{
		{ID: "b", Title: "约略", Date: "约 1990 年", Precision: "circa-year", Year: 1990, Tags: []string{"老宅"}},
		{ID: "a", Title: "区间", Date: "1980-1990", Precision: "range", Year: 1980, EndYear: 1990, Tags: []string{"老宅", "厨房"}},
		{ID: "c", Title: "未知", Date: "", Precision: "unknown", Tags: []string{}},
		{ID: "d", Title: "农历", Date: "农历腊月", Precision: "original", Tags: []string{"春节"}},
		{ID: "e", Title: "精确", Date: "1990-05", Precision: "month", Year: 1990, Tags: []string{"厨房"}},
	}
	view := BuildView(stories)
	if view.Total != 5 || len(view.Groups) != 2 || view.Groups[0].Year != 1980 || view.Groups[1].Year != 1990 {
		t.Fatalf("unexpected groups: %+v", view)
	}
	if len(view.Groups[1].Entries) != 2 || view.Groups[1].Entries[0].Date != "1990-05" || view.Groups[1].Entries[1].Date != "约 1990 年" {
		t.Fatalf("circa date changed or misordered: %+v", view.Groups[1].Entries)
	}
	if len(view.Unknown) != 2 || view.Unknown[0].ID != "c" || view.Unknown[1].ID != "d" {
		t.Fatalf("unknown bucket: %+v", view.Unknown)
	}
	if !slices.Equal(view.Tags, []TagCount{{Name: "厨房", Count: 2}, {Name: "春节", Count: 1}, {Name: "老宅", Count: 2}}) {
		t.Fatalf("tag counts: %+v", view.Tags)
	}
}

func TestFromEntryAndQuery(t *testing.T) {
	s, err := FromEntry(story.Entry{ID: "x", Title: "老宅", Date: "约 1990 年", Tags: nil})
	if err != nil || s.Precision != "circa-year" || s.Year != 1990 || s.Date != "约 1990 年" || s.Tags == nil {
		t.Fatalf("entry: %+v %v", s, err)
	}
	q := Query{Text: "  奶奶 ", Tag: " 老宅 ", Person: "   "}
	if err := q.Normalize(); err != nil || q.Text != "奶奶" || q.Tag != "老宅" || q.Person != "" {
		t.Fatalf("query: %+v %v", q, err)
	}
	for _, bad := range []Query{{Person: "short"}, {Text: "a\nb"}, {Tag: string(make([]byte, 41))}} {
		if err := bad.Normalize(); !errors.Is(err, ErrQuery) {
			t.Fatalf("accepted invalid query: %+v", bad)
		}
	}
}

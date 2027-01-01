// 分组时间线与检索结果。Timeline groups and search results.

// Package timeline 定义按日期精度分组的时间线与中文检索结果。
package timeline

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

// ErrQuery 表示范围、人物、标签或检索文字无效。
var ErrQuery = errors.New("invalid timeline query")

// Story 是时间线与检索结果中的故事摘要，日期保留原文与真实精度。
type Story struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Date      string   `json:"date"`
	Precision string   `json:"precision"`
	Year      int      `json:"year,omitempty"`
	EndYear   int      `json:"endYear,omitempty"`
	Place     string   `json:"place"`
	Tags      []string `json:"tags"`
}

// Group 汇总同一起始年份的记录，不补齐缺失的月日。
type Group struct {
	Year    int     `json:"year"`
	Entries []Story `json:"entries"`
}

// TagCount 是当前查看者可见故事的标签计数。
type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// View 把有起始年份的故事按年分组，未知与原文日期单独列出。
type View struct {
	Groups  []Group    `json:"groups"`
	Unknown []Story    `json:"unknown"`
	Tags    []TagCount `json:"tags"`
	Total   int        `json:"total"`
}

// Person 是检索命中的档案人物，仅管理员可读取。
type Person struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
}

// Query 描述组合过滤条件。成员请求不能指定人物。
type Query struct {
	Text   string `json:"text"`
	Tag    string `json:"tag,omitempty"`
	Person string `json:"person,omitempty"`
}

// Results 只包含当前查看者有权读取的命中项与计数。
type Results struct {
	People  []Person   `json:"people"`
	Stories []Story    `json:"stories"`
	Tags    []TagCount `json:"tags"`
	Total   int        `json:"total"`
}

// ValidScope 只接受全家或指定人物两种范围。
func ValidScope(scope string) bool { return scope == "family" || scope == "person" }

func valid(value string, limit int) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= limit
}

// Normalize 整理并校验查询；超长、控制字符或无效人物编号返回 ErrQuery。
func (q *Query) Normalize() error {
	q.Text, q.Tag, q.Person = strings.TrimSpace(q.Text), strings.TrimSpace(q.Tag), strings.TrimSpace(q.Person)
	if !valid(q.Text, 200) || !valid(q.Tag, 40) || !valid(q.Person, 36) || strings.ContainsAny(q.Text+q.Tag, "\r\n") {
		return ErrQuery
	}
	if q.Person != "" && len(q.Person) != 36 {
		return ErrQuery
	}
	return nil
}

// FromEntry 保留故事日期原文与精度；无法解析的日期视为无效数据。
func FromEntry(e story.Entry) (Story, error) {
	d, err := person.ParseDate(e.Date)
	if err != nil {
		return Story{}, err
	}
	tags := slices.Clone(e.Tags)
	if tags == nil {
		tags = []string{}
	}
	return Story{
		ID: e.ID, Title: e.Title, Date: d.Original, Precision: d.Precision,
		Year: d.Year, EndYear: d.EndYear, Place: e.Place, Tags: tags,
	}, nil
}

// TagCounts 统计可见故事的标签，按名称排序；空集合返回空数组。
func TagCounts(stories []Story) []TagCount {
	counts := map[string]int{}
	for _, s := range stories {
		for _, tag := range s.Tags {
			counts[tag]++
		}
	}
	out := make([]TagCount, 0, len(counts))
	for name, count := range counts {
		out = append(out, TagCount{Name: name, Count: count})
	}
	slices.SortFunc(out, func(a, b TagCount) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

func undated(s Story) bool {
	return s.Precision == "unknown" || s.Precision == "original" || s.Year <= 0
}

func sortStories(list []Story) {
	slices.SortStableFunc(list, func(a, b Story) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.ID, b.ID))
	})
}

// OrderStories 把有日期的故事排在前面，再按原文日期与稳定 ID 排序。
func OrderStories(list []Story) {
	slices.SortStableFunc(list, func(a, b Story) int {
		au, bu := undated(a), undated(b)
		if au != bu {
			if au {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.ID, b.ID))
	})
}

// BuildView 按起始年升序分组；约略年份和区间仍归入起始年，未知与农历原文单列。
func BuildView(stories []Story) View {
	out := View{Groups: []Group{}, Unknown: []Story{}, Tags: TagCounts(stories), Total: len(stories)}
	byYear := map[int][]Story{}
	for _, s := range stories {
		if undated(s) {
			out.Unknown = append(out.Unknown, s)
			continue
		}
		byYear[s.Year] = append(byYear[s.Year], s)
	}
	years := make([]int, 0, len(byYear))
	for year := range byYear {
		years = append(years, year)
	}
	slices.Sort(years)
	for _, year := range years {
		entries := byYear[year]
		sortStories(entries)
		out.Groups = append(out.Groups, Group{Year: year, Entries: entries})
	}
	sortStories(out.Unknown)
	return out
}

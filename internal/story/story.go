// 家庭故事和有序附件。Family stories and ordered attachments.

// Package story 定义家庭故事及其有序引用。
package story

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/StarTraceDev/HomeMemo/internal/person"
)

var (
	// ErrText 表示标题、正文或地名无效。
	ErrText = errors.New("invalid story text")
	// ErrDate 表示故事日期无法解析。
	ErrDate = errors.New("invalid story date")
	// ErrReference 表示关联缺失、重复或无权读取。
	ErrReference = errors.New("invalid story reference")
	// ErrConflict 表示故事版本已过期或目标不可用。
	ErrConflict = errors.New("story changed")
)

// Entry 用空编号和零版本新建故事，修订时必须提供读取到的版本。
type Entry struct {
	// Narration 仅在保存时指定暂存编号。Transient upload reference, cleared before returning the revision.
	Narration string   `json:"narration,omitempty"`
	ID        string   `json:"id"`
	Revision  int      `json:"revision"`
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	Date      string   `json:"date"`
	Place     string   `json:"place"`
	Narrator  string   `json:"narrator"`
	People    []string `json:"people"`
	Assets    []string `json:"assets"`
	Tags      []string `json:"tags"`
}

// Media 仅含选择附件所需的元数据，预览和播放另行鉴权。
type Media struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Format string `json:"format"`
}

// Library 提供当前账号的故事和可选附件，包括近期列表以外的媒体。
type Library struct {
	Homes   []person.Home `json:"homes,omitempty"`
	Stories []Entry       `json:"stories"`
	Media   []Media       `json:"media"`
}

func valid(s string, max int) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= max
}

// Normalize 规范文字并解析日期。关联对象的归属在保存事务内另行核对。
func (e *Entry) Normalize() (person.Date, error) {
	e.Title = strings.TrimSpace(e.Title)
	e.Place = strings.TrimSpace(e.Place)
	e.Date = strings.TrimSpace(e.Date)
	if e.Title == "" || strings.TrimSpace(e.Body) == "" || !valid(e.Title, 160) || !valid(e.Body, 50000) || !valid(e.Place, 240) || strings.ContainsAny(e.Title+e.Place, "\r\n") {
		return person.Date{}, ErrText
	}
	if e.Revision < 0 || (e.ID == "") != (e.Revision == 0) {
		return person.Date{}, ErrConflict
	}
	for _, ids := range [][]string{e.People, e.Assets} {
		seen := map[string]bool{}
		for _, id := range ids {
			if len(id) != 36 || seen[id] {
				return person.Date{}, ErrReference
			}
			seen[id] = true
		}
	}
	if e.People == nil {
		e.People = []string{}
	}
	if e.Assets == nil {
		e.Assets = []string{}
	}
	if len(e.Tags) > 16 {
		return person.Date{}, ErrText
	}
	tags := make([]string, 0, len(e.Tags))
	seenTags := map[string]bool{}
	for _, tag := range e.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if !valid(tag, 40) || strings.ContainsAny(tag, "\r\n") {
			return person.Date{}, ErrText
		}
		if !seenTags[tag] {
			seenTags[tag] = true
			tags = append(tags, tag)
		}
	}
	e.Tags = tags
	d, err := person.ParseDate(e.Date)
	if err != nil {
		return person.Date{}, ErrDate
	}
	return d, nil
}

// 离线阅读包内容选择。Offline reading copy selection.

// Package reader 把明确选择的故事整理成不依赖服务和脚本的阅读包。
package reader

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/StarTraceDev/HomeMemo/internal/person"
	"github.com/StarTraceDev/HomeMemo/internal/story"
)

// ErrSelection 表示未确认、选择失效或引用不在当前授权范围。
var ErrSelection = errors.New("invalid reading selection")

// Choice 固定故事版本和本篇允许带出的附件，顺序以已保存的故事为准。
type Choice struct {
	ID       string   `json:"id"`
	Revision int      `json:"revision"`
	Assets   []string `json:"assets"`
}

// Request 不接受目标路径、故事正文或人名。Audio 只承载本机解码后的单声道样本。
type Request struct {
	Stories   []Choice          `json:"stories"`
	Confirmed bool              `json:"confirmed"`
	English   bool              `json:"english"`
	Audio     map[string]string `json:"audio"`
}

type link struct{ Title, Path string }
type group struct {
	Name  string
	Links []link
}
type attachment struct {
	Path  string
	Photo bool
}
type page struct {
	Title, Body, Place, Date, Narrator, Path string
	Names                                    []string
	Files                                    []attachment
	Previous, Next                           string
}
type resource struct {
	id string
	attachment
}

// Book 只包含选中版本的可读字段，内部标识不得用作输出文件名。
type Book struct {
	English       bool
	Pages         []page
	People, Years []group
	files         []resource
}

func addGroup(groups *[]group, index map[string]int, key, name string, l link) {
	i, ok := index[key]
	if !ok {
		i = len(*groups)
		index[key] = i
		*groups = append(*groups, group{Name: name})
	}
	g := &(*groups)[i]
	g.Links = append(g.Links, l)
}

// Select 只从当前账号重新读取的资料生成内容。拒绝重复、过期或越界的引用。
func Select(r Request, lib story.Library, profiles []person.Profile) (Book, error) {
	var empty Book
	if !r.Confirmed || len(r.Stories) == 0 {
		return empty, ErrSelection
	}
	b := Book{English: r.English}
	entries := map[string]story.Entry{}
	for _, e := range lib.Stories {
		entries[e.ID] = e
	}
	names := map[string]string{}
	for _, p := range profiles {
		names[p.ID] = p.Name
	}
	formats := map[string]string{}
	for _, m := range lib.Media {
		formats[m.ID] = m.Format
	}
	people, years := map[string]int{}, map[string]int{}
	used := map[string]attachment{}
	for i, c := range r.Stories {
		e, ok := entries[c.ID]
		if !ok || e.Revision != c.Revision {
			return empty, ErrSelection
		}
		delete(entries, c.ID)
		p := page{Title: e.Title, Body: e.Body, Place: e.Place, Date: e.Date, Path: fmt.Sprintf("story-%d.html", i+1)}
		if i > 0 {
			p.Previous = b.Pages[i-1].Path
			b.Pages[i-1].Next = p.Path
		}
		l := link{p.Title, p.Path}
		date, err := person.ParseDate(e.Date)
		if err != nil {
			return empty, err
		}
		year := e.Date
		if date.Precision == "year" || date.Precision == "day" || date.Precision == "month" {
			year = strconv.Itoa(date.Year)
		}
		if year == "" {
			year = "日期不详"
			if r.English {
				year = "Undated"
			}
		}
		addGroup(&b.Years, years, year, year, l)
		for _, id := range e.People {
			if names[id] == "" {
				return empty, ErrSelection
			}
			p.Names = append(p.Names, names[id])
			addGroup(&b.People, people, id, names[id], l)
		}
		if e.Narrator != "" {
			p.Narrator = names[e.Narrator]
			if p.Narrator == "" {
				return empty, ErrSelection
			}
			if !slices.Contains(e.People, e.Narrator) {
				addGroup(&b.People, people, e.Narrator, p.Narrator, l)
			}
		}
		chosen := map[string]bool{}
		for _, id := range c.Assets {
			if chosen[id] || formats[id] == "" {
				return empty, ErrSelection
			}
			chosen[id] = true
		}
		for _, id := range e.Assets {
			if !chosen[id] {
				continue
			}
			delete(chosen, id)
			file, ok := used[id]
			if !ok {
				ext := "wav"
				switch formats[id] {
				case "jpeg", "png":
					file.Photo = true
					ext = "jpg"
				case "mp3", "wav", "m4a":
					if r.Audio[id] == "" {
						return empty, ErrSelection
					}
				default:
					return empty, ErrSelection
				}
				file.Path = fmt.Sprintf("media-%d.%s", len(b.files)+1, ext)
				used[id] = file
				b.files = append(b.files, resource{id, file})
			}
			p.Files = append(p.Files, file)
		}
		if len(chosen) != 0 {
			return empty, ErrSelection
		}
		b.Pages = append(b.Pages, p)
	}
	total := 0
	for id, data := range r.Audio {
		total += len(data)
		if total > 32<<20 {
			return empty, ErrSelection
		}
		if item, ok := used[id]; !ok || item.Photo {
			return empty, ErrSelection
		}
	}
	return b, nil
}

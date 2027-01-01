// 曾居地、房屋照片与地址。Residence history, photos and addresses.

package person

import (
	"cmp"
	"slices"
	"strings"
)

// Home 表示一次居住记录。精确地址和照片编号在未授权时省略。
type Home struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Period  string `json:"period"`
	Address string `json:"address,omitempty"`
	Photo   string `json:"photo,omitempty"`
}

// OrderHomes 保留日期原文，按起始年排列，不为无法确定年份的记录推算年代。
func OrderHomes(homes []Home) error {
	type dated struct {
		home Home
		year int
		date string
	}
	ordered := make([]dated, 0, len(homes))
	for _, h := range homes {
		h.Name = strings.TrimSpace(h.Name)
		h.Period = strings.TrimSpace(h.Period)
		h.Address = strings.TrimSpace(h.Address)
		if h.Name == "" || !line(h.Name, 240) || !line(h.Address, 500) {
			return ErrFields
		}
		d, err := ParseDate(h.Period)
		if err != nil {
			return err
		}
		if d.Year == 0 {
			d.Year = 10000
		}
		key := ""
		if d.Precision == "day" || d.Precision == "month" {
			key = d.Original
		}
		ordered = append(ordered, dated{h, d.Year, key})
	}
	slices.SortStableFunc(ordered, func(a, b dated) int { return cmp.Or(cmp.Compare(a.year, b.year), cmp.Compare(a.date, b.date)) })
	for i, d := range ordered {
		homes[i] = d.home
	}
	return nil
}

// 人物字段与历史日期校验。Person field and historical date validation.

// Package person 定义不依赖登录账号的人物资料与历史日期。
package person

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	// ErrName 表示姓名为空或超过限制。
	ErrName = errors.New("invalid person name")
	// ErrFields 表示其他字段含无效字符或超过限制。
	ErrFields = errors.New("invalid profile fields")
	// ErrDate 表示日期格式错误或生卒顺序冲突。
	ErrDate = errors.New("invalid life dates")
	// ErrConflict 表示待编辑人物不存在或已被更新。
	ErrConflict = errors.New("profile changed")
)

// Profile 通过稳定 ID 标识人物。仅新建时 ID 为空且 Revision 为零。
type Profile struct {
	Homes      []Home            `json:"homes,omitempty"`
	Portraits  map[string]string `json:"portraits,omitempty"`
	ID         string            `json:"id"`
	Revision   int               `json:"revision"`
	Name       string            `json:"name"`
	Aliases    []string          `json:"aliases"`
	Birth      string            `json:"birth"`
	Death      string            `json:"death"`
	BirthPlace string            `json:"birthPlace"`
	DeathPlace string            `json:"deathPlace"`
	Bio        string            `json:"bio"`
	Notes      string            `json:"notes"`
}

// Date 保留原文和实际精度，缺失的月日不参与推算。
type Date struct {
	Original  string `json:"original"`
	Calendar  string `json:"calendar"`
	Precision string `json:"precision"`
	Year      int    `json:"year,omitempty"`
	EndYear   int    `json:"endYear,omitempty"`
}

var yearPattern = regexp.MustCompile(`^(约|[cC][.])? *([0-9]{4}) *年?$`)
var rangePattern = regexp.MustCompile(`^([0-9]{4}) *[–至-] *([0-9]{4})$`)

func parseDate(value string) (Date, bool) {
	d := Date{Original: value, Calendar: "gregorian"}
	if value == "" {
		return Date{Precision: "unknown"}, true
	}
	for _, prefix := range []string{"农历", "農曆", "lunar "} {
		if strings.HasPrefix(strings.ToLower(value), prefix) {
			d.Calendar, d.Precision = "lunar", "original"
			return d, strings.TrimSpace(value[len(prefix):]) != ""
		}
	}
	if m := yearPattern.FindStringSubmatch(value); m != nil {
		d.Precision = "year"
		if m[1] != "" {
			d.Precision = "circa-year"
		}
		d.Year, _ = strconv.Atoi(m[2])
		return d, d.Year > 0
	}
	if m := rangePattern.FindStringSubmatch(value); m != nil {
		d.Precision = "range"
		d.Year, _ = strconv.Atoi(m[1])
		d.EndYear, _ = strconv.Atoi(m[2])
		return d, d.Year > 0 && d.EndYear >= d.Year
	}
	layout := "2006-01-02"
	d.Precision = "day"
	if len(value) == 7 {
		layout = "2006-01"
		d.Precision = "month"
	}
	parsed, err := time.Parse(layout, value)
	d.Year = parsed.Year()
	return d, err == nil && d.Year > 0
}

func valid(value string, limit int) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= limit
}

func line(value string, limit int) bool {
	return valid(value, limit) && !strings.ContainsAny(value, "\r\n")
}

// Normalize 校验并整理输入。日期只按双方都确定的精度比较，不假设约略年份或农历的公历界限。
func (p *Profile) Normalize() (Date, Date, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || !line(p.Name, 120) {
		return Date{}, Date{}, ErrName
	}
	if len(p.Aliases) > 32 || !valid(p.Bio, 4000) || !valid(p.Notes, 4000) {
		return Date{}, Date{}, ErrFields
	}
	aliases := make([]string, 0, len(p.Aliases))
	for _, a := range p.Aliases {
		a = strings.TrimSpace(a)
		if !line(a, 120) {
			return Date{}, Date{}, ErrFields
		}
		if a != "" {
			aliases = append(aliases, a)
		}
	}
	p.Aliases = aliases
	p.BirthPlace, p.DeathPlace = strings.TrimSpace(p.BirthPlace), strings.TrimSpace(p.DeathPlace)
	if !line(p.BirthPlace, 240) || !line(p.DeathPlace, 240) {
		return Date{}, Date{}, ErrFields
	}
	p.Birth, p.Death = strings.TrimSpace(p.Birth), strings.TrimSpace(p.Death)
	return datePair(p.Birth, p.Death)
}

func datePair(first, last string) (Date, Date, error) {
	if !line(first, 120) || !line(last, 120) {
		return Date{}, Date{}, ErrDate
	}
	start, ok := parseDate(first)
	end, endOK := parseDate(last)
	if !ok || !endOK || reversed(start, end) {
		return Date{}, Date{}, ErrDate
	}
	return start, end, nil
}

func reversed(birth, death Date) bool {
	if birth.Year == 0 || death.Year == 0 || birth.Precision == "circa-year" || death.Precision == "circa-year" {
		return false
	}
	if death.EndYear != 0 {
		return birth.Year > death.EndYear
	}
	if birth.Year != death.Year {
		return birth.Year > death.Year
	}
	if (birth.Precision == "day" || birth.Precision == "month") && (death.Precision == "day" || death.Precision == "month") {
		n := min(len(birth.Original), len(death.Original))
		return birth.Original[:n] > death.Original[:n]
	}
	return false
}

// ParseDate 解析单个历史日期，保留原文与真实精度，未知日期不补月日。
func ParseDate(text string) (Date, error) {
	d, _, err := datePair(strings.TrimSpace(text), "")
	return d, err
}

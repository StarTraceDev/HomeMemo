// 人物字段与历史日期校验测试。Person field and historical date validation tests.

package person

import "testing"

func TestDates(t *testing.T) {
	for _, tc := range []struct{ raw, precision string }{
		{"", "unknown"}, {"2000-02-29", "day"}, {"1980-10", "month"}, {"1930", "year"}, {"约 1990 年", "circa-year"}, {"c. 1900", "circa-year"}, {"农历闰四月初三", "original"}, {"1990–1993", "range"},
	} {
		d, ok := parseDate(tc.raw)
		if !ok || d.Original != tc.raw || d.Precision != tc.precision {
			t.Errorf("lost precision for %q", tc.raw)
		}
	}
	for _, raw := range []string{"1900-02-29", "2025-13", "0000", "约 0000 年", "1985–1984", "unknown"} {
		if _, ok := parseDate(raw); ok {
			t.Errorf("invalid %q", raw)
		}
	}
}

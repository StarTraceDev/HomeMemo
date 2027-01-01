// 资料受众与授权名单测试。Access lists and sharing rules tests.

package audience

import (
	"slices"
	"testing"
)

func TestScope(t *testing.T) {
	links := []Link{
		{"first", "second", "parent"}, {"second", "third", "biological"}, {"third", "fourth", "parent"}, {"fourth", "fifth", "biological"},
		{"first", "sibling", "parent"}, {"sibling", "cousin", "biological"}, {"second", "partner", "spouse"}, {"second", "brother", "sibling"},
		{"second", "half", "halfSibling"}, {"second", "step", "step"}, {"second", "foster", "foster"}, {"second", "adopt", "adoptive"},
		{"first", "third", "parent"}, {"fifth", "first", "parent"},
	}
	ids := []string{"first", "second", "third", "fourth", "fifth", "sibling", "cousin", "partner", "brother", "half", "step", "foster", "adopt", "future"}
	for _, tc := range []struct {
		rule Rule
		want []string
	}{
		{Rule{Mode: "private"}, []string{}},
		{Rule{Mode: "close"}, []string{"brother", "first", "third"}},
		{Rule{Mode: "close", Add: []string{"partner", "half"}, Deny: []string{"half", "brother"}}, []string{"first", "partner", "third"}},
		{Rule{Mode: "people", Add: []string{"cousin", "partner"}}, []string{"cousin", "partner"}},
		{Rule{Mode: "branch", Root: "sibling"}, []string{"cousin", "sibling"}},
	} {
		got, err := Resolve("second", tc.rule, ids, links)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatal(tc.rule, got, err)
		}
	}
	all, err := Resolve("first", Rule{Mode: "descendants"}, ids, links)
	if err != nil || !slices.Equal(all, []string{"cousin", "fifth", "fourth", "second", "sibling", "third"}) {
		t.Fatal(all, err)
	}
	for _, rule := range []Rule{{Mode: "all"}, {Mode: "people", Add: []string{"unverified"}}, {Mode: "private", Add: []string{"sibling"}}, {Mode: "branch"}} {
		if _, err := Resolve("second", rule, ids, links); err == nil {
			t.Fatal(rule)
		}
	}
}

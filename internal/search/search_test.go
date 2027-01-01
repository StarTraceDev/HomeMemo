// 中文分词与全文检索测试。Chinese tokenization and full-text search tests.

package search

import (
	"strings"
	"testing"
)

func TestSplitChineseLengths(t *testing.T) {
	terms := Split("高奶奶在老宅厨房")
	for _, token := range []string{"高", "奶", "奶", "老", "宅", "厨", "房"} {
		if !strings.Contains(" "+terms.Unigrams+" ", " "+token+" ") {
			t.Fatalf("missing unigram %q in %q", token, terms.Unigrams)
		}
	}
	for _, token := range []string{"奶奶", "老宅", "宅厨", "厨房"} {
		if !strings.Contains(" "+terms.Bigrams+" ", " "+token+" ") {
			t.Fatalf("missing bigram %q in %q", token, terms.Bigrams)
		}
	}
	if terms.Words != "" {
		t.Fatalf("unexpected words: %q", terms.Words)
	}
}

func TestSplitMixedText(t *testing.T) {
	terms := Split("约 1990 年，Family-Kitchen 2")
	if terms.Unigrams != "约 年" || terms.Bigrams != "" || terms.Words != "1990 family kitchen 2" {
		t.Fatalf("unexpected terms: %+v", terms)
	}
}

func TestMatchLengths(t *testing.T) {
	for input, want := range map[string]string{
		"高":     `unigrams : "高"`,
		"奶奶":    `bigrams : "奶奶"`,
		"老宅厨房":  `bigrams : "老宅 宅厨 厨房"`,
		"奶奶 老宅": `bigrams : "奶奶" AND bigrams : "老宅"`,
		"1990":  `words : "1990"`,
	} {
		got, ok := Match(input)
		if !ok || got != want {
			t.Fatalf("Match(%q) = %q, %v; want %q", input, got, ok, want)
		}
	}
	if _, ok := Match(" ，。 "); ok {
		t.Fatal("punctuation should not produce a query")
	}
	if _, ok := Match(""); ok {
		t.Fatal("empty query")
	}
}

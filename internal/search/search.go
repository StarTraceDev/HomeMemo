// 中文分词与全文检索。Chinese tokenization and full-text search.

// Package search 提供离线中文分词与 FTS5 查询构造。
// 索引把汉字拆成单字与相邻双字词项，分别写入不同列，查询按同样规则组合，
// 使“高”“奶奶”“老宅厨房”等不同长度的查询都不依赖外部分词服务或 trigram。
package search

import (
	"strings"
	"unicode"
)

// Terms 保存写入 FTS5 的三类词项，词项之间以空格分隔。
type Terms struct {
	Unigrams string
	Bigrams  string
	Words    string
}

type segment struct {
	han  bool
	text []rune
}

func segments(text string) []segment {
	out := []segment{}
	var current segment
	flush := func() {
		if len(current.text) > 0 {
			out = append(out, current)
			current = segment{}
		}
	}
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r):
			if len(current.text) > 0 && !current.han {
				flush()
			}
			current.han = true
			current.text = append(current.text, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if len(current.text) > 0 && current.han {
				flush()
			}
			current.han = false
			current.text = append(current.text, unicode.ToLower(r))
		default:
			flush()
		}
	}
	flush()
	return out
}

// Split 按单字、相邻双字和拉丁词拆分文本，不改变原文字符。
func Split(text string) Terms {
	unigrams := []string{}
	bigrams := []string{}
	words := []string{}
	for _, seg := range segments(text) {
		if seg.han {
			for i, r := range seg.text {
				unigrams = append(unigrams, string(r))
				if i+1 < len(seg.text) {
					bigrams = append(bigrams, string(seg.text[i:i+2]))
				}
			}
			continue
		}
		words = append(words, string(seg.text))
	}
	return Terms{strings.Join(unigrams, " "), strings.Join(bigrams, " "), strings.Join(words, " ")}
}

// Match 把查询转换为只引用本包生成词项的 FTS5 MATCH 表达式。
// 空查询或只含标点时返回 false，调用方应按无结果处理。
func Match(text string) (string, bool) {
	parts := []string{}
	for _, seg := range segments(text) {
		if !seg.han {
			parts = append(parts, `words : "`+string(seg.text)+`"`)
			continue
		}
		if len(seg.text) == 1 {
			parts = append(parts, `unigrams : "`+string(seg.text[0])+`"`)
			continue
		}
		tokens := make([]string, 0, len(seg.text)-1)
		for i := 0; i+1 < len(seg.text); i++ {
			tokens = append(tokens, string(seg.text[i:i+2]))
		}
		parts = append(parts, `bigrams : "`+strings.Join(tokens, " ")+`"`)
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, " AND "), true
}

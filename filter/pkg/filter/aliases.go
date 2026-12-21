package filter

import (
	"regexp"
	"strings"
)

var redBlackAlias = regexp.MustCompile(`(?i)rbtree|red[- ]black[ ]tree`)

// 将独立的英文术语转换成词典中的中文名称，允许英文术语紧贴中文。
// 不替换 myrbtree、rbtree_map 等标识符中的子串。
func normalizeKeywordAliases(text string) string {
	matches := redBlackAlias.FindAllStringIndex(text, -1)
	var result strings.Builder
	start := 0
	for _, m := range matches {
		if m[0] > 0 && isIdentifierByte(text[m[0]-1]) {
			continue
		}
		if m[1] < len(text) && isIdentifierByte(text[m[1]]) {
			continue
		}
		result.WriteString(text[start:m[0]])
		result.WriteString("红黑树")
		start = m[1]
	}
	result.WriteString(text[start:])
	return result.String()
}
func isIdentifierByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

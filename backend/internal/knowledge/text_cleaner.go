package knowledge

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type TextCleaner struct{}

func NewTextCleaner() *TextCleaner {
	return &TextCleaner{}
}

func (c *TextCleaner) Clean(input string) string {
	if !utf8.ValidString(input) {
		return ""
	}

	// 统一换行符
	input = strings.ReplaceAll(input, "\r\n", "\n")
	input = strings.ReplaceAll(input, "\r", "\n")

	lines := strings.Split(input, "\n")

	var result []string

	for _, line := range lines {
		var builder strings.Builder

		for _, r := range line {
			// 保留 Tab，其他无效控制字符删除
			if unicode.IsControl(r) && r != '\t' {
				continue
			}

			builder.WriteRune(r)
		}

		// 清理行内多余空格，但保留 Markdown 格式
		cleaned := strings.TrimSpace(builder.String())

		var normalized strings.Builder
		lastWasSpace := false

		for _, r := range cleaned {
			if r == ' ' || r == '\t' {
				if !lastWasSpace {
					normalized.WriteRune(r)
				}
				lastWasSpace = true
				continue
			}

			normalized.WriteRune(r)
			lastWasSpace = false
		}

		result = append(result, normalized.String())
	}

	// 连续空行最多保留一个
	output := strings.Join(result, "\n")

	for strings.Contains(output, "\n\n\n") {
		output = strings.ReplaceAll(output, "\n\n\n", "\n\n")
	}

	return strings.TrimSpace(output)
}

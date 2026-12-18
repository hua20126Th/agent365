package knowledge

import (
	"context"
	"errors"
	"io"
	"unicode/utf8"
)

type TextParser struct{}

func NewTextParser() *TextParser {
	return &TextParser{}
}

func (p *TextParser) SupportedExtensions() []string {
	return []string{".txt", ".md", ".markdown"}
}

func (p *TextParser) Parse(
	ctx context.Context,
	reader io.Reader,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	content, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}

	if !utf8.Valid(content) {
		return "", errors.New("text file must be UTF-8 encoded")
	}

	return string(content), nil
}

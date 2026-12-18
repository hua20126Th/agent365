package knowledge

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
)

// Parser 统一文档解析接口
type Parser interface {
	Parse(ctx context.Context, reader io.Reader) (string, error)
	SupportedExtensions() []string
}

// ParserRegistry 管理所有解析器
type ParserRegistry struct {
	parsers map[string]Parser
}

func NewParserRegistry(parsers ...Parser) *ParserRegistry {
	registry := &ParserRegistry{
		parsers: make(map[string]Parser),
	}

	for _, parser := range parsers {
		for _, ext := range parser.SupportedExtensions() {
			ext = strings.ToLower(ext)
			if !strings.HasPrefix(ext, ".") {
				ext = "." + ext
			}
			registry.parsers[ext] = parser
		}
	}

	return registry
}

// Get 根据文件名获取解析器
func (r *ParserRegistry) Get(filename string) (Parser, error) {
	ext := strings.ToLower(filepath.Ext(filename))

	parser, ok := r.parsers[ext]
	if !ok {
		return nil, errors.New("unsupported document format: " + ext)
	}

	return parser, nil
}

// NewDefaultParserRegistry 注册内置 PDF、DOCX、TXT/Markdown 解析器。
func NewDefaultParserRegistry() *ParserRegistry {
	return NewParserRegistry(NewPDFParser(), NewDOCXParser(), NewTextParser())
}

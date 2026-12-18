package knowledge

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// ChunkOptions 文本分块配置
type ChunkOptions struct {
	ChunkSize    int
	ChunkOverlap int
	MinChunkSize int
}

// Chunk 文本分块结果
type Chunk struct {
	Index     int    `json:"index"`
	Content   string `json:"content"`
	CharCount int    `json:"char_count"`
}

// DefaultChunkOptions 默认分块配置
func DefaultChunkOptions() ChunkOptions {
	return ChunkOptions{
		ChunkSize:    1000,
		ChunkOverlap: 150,
		MinChunkSize: 100,
	}
}

// Chunker 文本分块器
type Chunker struct {
	options ChunkOptions
}

// NewChunker 创建分块器
func NewChunker(options ChunkOptions) (*Chunker, error) {
	if options.ChunkSize <= 0 {
		return nil, errors.New("chunk size must be greater than zero")
	}

	if options.ChunkOverlap < 0 ||
		options.ChunkOverlap >= options.ChunkSize {
		return nil, errors.New("invalid chunk overlap")
	}

	if options.MinChunkSize < 0 ||
		options.MinChunkSize > options.ChunkSize {
		return nil, errors.New("invalid minimum chunk size")
	}

	return &Chunker{
		options: options,
	}, nil
}

// Split 将文本切分为多个 Chunk
func (c *Chunker) Split(content string) ([]Chunk, error) {
	content = strings.TrimSpace(content)

	if content == "" {
		return nil, nil
	}

	if !utf8.ValidString(content) {
		return nil, errors.New("invalid UTF-8 text")
	}

	runes := []rune(content)
	total := len(runes)

	var chunks []Chunk

	start := 0

	for start < total {
		end := start + c.options.ChunkSize

		if end >= total {
			end = total
		} else {
			// 优先寻找段落边界，避免破坏段落结构
			minBoundary := start + c.options.ChunkSize*7/10

			for i := end - 1; i >= minBoundary; i-- {
				if runes[i] == '\n' {
					end = i + 1
					break
				}
			}
		}

		if end <= start {
			return nil, errors.New("invalid chunk boundary")
		}

		text := strings.TrimSpace(string(runes[start:end]))

		if text != "" {
			chunks = append(chunks, Chunk{
				Index:     len(chunks),
				Content:   text,
				CharCount: utf8.RuneCountInString(text),
			})
		}

		if end >= total {
			break
		}

		// 下一块从上一块末尾向前回退，实现重叠
		nextStart := end - c.options.ChunkOverlap

		if nextStart <= start {
			nextStart = end
		}

		start = nextStart
	}

	// 合并过短的最后一块，避免产生无意义的小片段
	if len(chunks) >= 2 {
		last := &chunks[len(chunks)-1]

		if last.CharCount < c.options.MinChunkSize {
			previous := &chunks[len(chunks)-2]

			merged := strings.TrimSpace(
				previous.Content + "\n" + last.Content,
			)

			if utf8.RuneCountInString(merged) <=
				c.options.ChunkSize+c.options.ChunkOverlap {
				previous.Content = merged
				previous.CharCount = utf8.RuneCountInString(merged)
				chunks = chunks[:len(chunks)-1]
			}
		}
	}

	// 重新编号
	for i := range chunks {
		chunks[i].Index = i
	}

	return chunks, nil
}

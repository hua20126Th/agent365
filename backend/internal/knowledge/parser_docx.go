package knowledge

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

type DOCXParser struct{}

func NewDOCXParser() *DOCXParser {
	return &DOCXParser{}
}

func (p *DOCXParser) SupportedExtensions() []string {
	return []string{".docx"}
}

func (p *DOCXParser) Parse(
	ctx context.Context,
	reader io.Reader,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	data, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}

	if len(data) == 0 {
		return "", errors.New("empty DOCX file")
	}

	archive, err := zip.NewReader(
		bytes.NewReader(data),
		int64(len(data)),
	)
	if err != nil {
		return "", err
	}

	var documentXML io.ReadCloser

	for _, file := range archive.File {
		if file.Name == "word/document.xml" {
			documentXML, err = file.Open()
			if err != nil {
				return "", err
			}
			break
		}
	}

	if documentXML == nil {
		return "", errors.New("DOCX document.xml not found")
	}

	defer documentXML.Close()

	decoder := xml.NewDecoder(documentXML)

	var output strings.Builder
	inParagraph := false

	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		token, err := decoder.Token()

		if err == io.EOF {
			break
		}

		if err != nil {
			return "", err
		}

		switch value := token.(type) {
		case xml.StartElement:
			switch value.Name.Local {
			case "p":
				inParagraph = true
			case "tab":
				if inParagraph {
					output.WriteByte('\t')
				}
			case "br", "cr":
				if inParagraph {
					output.WriteByte('\n')
				}
			}

		case xml.CharData:
			if inParagraph {
				output.Write(value)
			}

		case xml.EndElement:
			if value.Name.Local == "p" && inParagraph {
				output.WriteByte('\n')
				inParagraph = false
			}
		}
	}

	result := strings.TrimSpace(output.String())

	if result == "" {
		return "", errors.New("no extractable text found in DOCX")
	}

	return result, nil
}

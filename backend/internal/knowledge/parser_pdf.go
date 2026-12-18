package knowledge

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/ledongthuc/pdf"
)

type PDFParser struct{}

func NewPDFParser() *PDFParser {
	return &PDFParser{}
}

func (p *PDFParser) SupportedExtensions() []string {
	return []string{".pdf"}
}

func (p *PDFParser) Parse(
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
		return "", errors.New("empty PDF file")
	}

	pdfReader, err := pdf.NewReader(
		bytes.NewReader(data),
		int64(len(data)),
	)
	if err != nil {
		return "", err
	}

	textReader, err := pdfReader.GetPlainText()
	if err != nil {
		return "", err
	}

	var output bytes.Buffer

	buffer := make([]byte, 32*1024)

	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		n, readErr := textReader.Read(buffer)

		if n > 0 {
			output.Write(buffer[:n])
		}

		if readErr == io.EOF {
			break
		}

		if readErr != nil {
			return "", readErr
		}
	}

	if output.Len() == 0 {
		return "", errors.New("no extractable text found in PDF")
	}

	return output.String(), nil
}

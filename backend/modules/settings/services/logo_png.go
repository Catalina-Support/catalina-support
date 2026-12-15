package services

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
)

// LogoForPDF returns the light logo as PNG for generated documents. Custom JPEG and WebP logos are
// converted; SVG logos are not rasterized and the caller falls back to the factory logo.
func (s *Service) LogoForPDF() ([]byte, error) {
	file, err := s.LogoFor(VariantLight)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(file.Path)
	if err != nil {
		return nil, translate(err)
	}
	if file.ContentType == "image/png" {
		return data, nil
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrLogoInvalid
	}

	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, errors.Join(ErrLogoInvalid, err)
	}
	return out.Bytes(), nil
}

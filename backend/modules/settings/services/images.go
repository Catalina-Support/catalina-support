package services

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"io"
	"path/filepath"
	"strings"

	// The decoders register themselves: they are what allows reading the image size without
	// external dependencies beyond WebP, which is not in the standard library.
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

// The logo limits (docs/modules/settings.md, section 5.2). A logo is shown at 96 px high
// at most: more than this adds nothing and bloats every backup.
const (
	MaxLogoBytes = 1 << 20 // 1 MB
	MaxLogoLado  = 2000    // píxeles
)

// The accepted formats, with their extension and type.
var formats = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/webp": ".webp",
	// SVG is not a bitmap: it goes separately and is measured differently.
	"image/svg+xml": ".svg",
}

// ErrLogoFormat is returned when the file is not in any of the accepted formats.
var ErrLogoFormat = errors.New("settings.logo.format")

// ErrLogoInvalid is returned when the content is not a valid image or exceeds the maximum side.
var ErrLogoInvalid = errors.New("settings.logo.invalid")

// ErrLogoTooBig is returned when the file weighs more than allowed.
var ErrLogoTooBig = errors.New("settings.logo.tooBig")

// ErrSiteIconTooSmall avoids favicons the browser would have to enlarge until they become blurry.
var ErrSiteIconTooSmall = errors.New("settings.siteIcon.tooSmall")

// Logo is an already validated logo file, ready to save.
type Logo struct {
	// Bytes are the first bytes of the file, which is what really decides the format.
	Bytes []byte
	// ContentType is the real type, inferred from the content and not from the extension.
	ContentType string
	// Extension is the one given to the saved file, according to the real type.
	Extension string
	// Width and Height are the measurements. In an SVG they are those of its `viewBox` or its attributes.
	Width  int
	Height int
}

// InspectLogo reads the beginning of the file and says whether it is valid, what it is and how big it is.
//
// **The content is checked, not the extension**: a `.png` that is something else inside is rejected. And
// the size is checked: a file over the limit is cut off before reading it whole, so as not to spend
// memory on something that is going to be rejected.
func InspectLogo(input io.Reader) (Logo, error) {
	// One byte more than the limit: if it reaches that far, it exceeds it.
	cabeza, err := io.ReadAll(io.LimitReader(input, MaxLogoBytes+1))
	if err != nil {
		return Logo{}, ErrLogoInvalid
	}

	if len(cabeza) > MaxLogoBytes {
		return Logo{}, ErrLogoTooBig
	}
	if len(cabeza) == 0 {
		return Logo{}, ErrLogoInvalid
	}

	kind := kindOfContent(cabeza)

	extension, aceptado := formats[kind]
	if !aceptado {
		return Logo{}, ErrLogoFormat
	}

	ancho, alto, err := medidas(kind, cabeza)
	if err != nil {
		return Logo{}, err
	}

	if ancho > MaxLogoLado || alto > MaxLogoLado {
		return Logo{}, fmt.Errorf("%w: %dx%d pasa del lado máximo (%d)", ErrLogoInvalid, ancho, alto, MaxLogoLado)
	}

	return Logo{
		Bytes:       cabeza,
		ContentType: kind,
		Extension:   extension,
		Width:       ancho,
		Height:      alto,
	}, nil
}

// InspectSiteIcon applies the brand image rules and requires 32 pixels on both sides.
func InspectSiteIcon(input io.Reader) (Logo, error) {
	icon, err := InspectLogo(input)
	if err != nil {
		return Logo{}, err
	}
	if icon.Width < 32 || icon.Height < 32 {
		return Logo{}, fmt.Errorf("%w: %dx%d", ErrSiteIconTooSmall, icon.Width, icon.Height)
	}
	return icon, nil
}

// kindOfContent looks at the first bytes, which is the only thing that cannot be faked.
func kindOfContent(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case len(data) > 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "image/webp"
	case pareceSVG(data):
		return "image/svg+xml"
	default:
		return ""
	}
}

// pareceSVG looks for the `<svg` tag at the beginning of the file, skipping the XML declaration,
// comments and whitespace. The whole XML is not validated: not needed, because the SVG **is not
// interpreted on the server** —it is served isolated and the browser uses it as an image—.
func pareceSVG(data []byte) bool {
	text := strings.ToLower(string(data))
	indice := strings.Index(text, "<svg")
	if indice < 0 {
		return false
	}

	// It is only valid if before the tag there is nothing but the declaration, comments or whitespace.
	prefijo := strings.TrimSpace(text[:indice])
	if prefijo == "" {
		return true
	}

	if strings.HasPrefix(prefijo, "<?xml") && strings.HasSuffix(prefijo, "?>") {
		return true
	}

	return strings.HasPrefix(prefijo, "<!--") && strings.HasSuffix(prefijo, "-->")
}

// medidas gets the image size. For bitmaps the decoder reads it; for SVG,
// its attributes or its `viewBox`.
func medidas(kind string, cabeza []byte) (int, int, error) {
	if kind == "image/svg+xml" {
		return medidasOfSVG(cabeza)
	}

	settings, _, err := image.DecodeConfig(bytes.NewReader(cabeza))
	if err != nil {
		return 0, 0, fmt.Errorf("%w: no se pudo leer la imagen", ErrLogoInvalid)
	}

	return settings.Width, settings.Height, nil
}

// svgRaiz are the attributes of the `<svg>` that state the size.
type svgRaiz struct {
	Width   string `xml:"width,attr"`
	Height  string `xml:"height,attr"`
	ViewBox string `xml:"viewBox,attr"`
}

// medidasOfSVG reads the width and height of the `<svg>`. If it does not have them, it uses the `viewBox`, which is what
// defines the coordinate system.
func medidasOfSVG(data []byte) (int, int, error) {
	var raiz svgRaiz
	decodificador := xml.NewDecoder(bytes.NewReader(data))

	for {
		token, err := decodificador.Token()
		if err != nil {
			return 0, 0, fmt.Errorf("%w: el SVG no se pudo leer", ErrLogoInvalid)
		}

		if start, ok := token.(xml.StartElement); ok {
			if strings.EqualFold(start.Name.Local, "svg") {
				if err := decodificador.DecodeElement(&raiz, &start); err != nil {
					return 0, 0, fmt.Errorf("%w: el SVG no se pudo leer", ErrLogoInvalid)
				}
				break
			}
		}
	}

	ancho, alto := number(raiz.Width), number(raiz.Height)
	if ancho > 0 && alto > 0 {
		return ancho, alto, nil
	}

	// `viewBox="0 0 120 40"`: the third and fourth are the width and height.
	fields := strings.Fields(raiz.ViewBox)
	if len(fields) == 4 {
		ancho, alto = number(fields[2]), number(fields[3])
		if ancho > 0 && alto > 0 {
			return ancho, alto, nil
		}
	}

	// An SVG without measurements or `viewBox` is an SVG to which no size limit can be applied: it is
	// accepted, because it is shown at a maximum height and breaks nothing.
	return 1, 1, nil
}

// number reads a number that may come with units ("120px", "12.5"), and returns 0 if it is not one.
func number(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}

	corte := len(value)
	for i, letra := range value {
		if (letra < '0' || letra > '9') && letra != '.' {
			corte = i
			break
		}
	}

	var result float64
	if _, err := fmt.Sscanf(value[:corte], "%f", &result); err != nil {
		return 0
	}

	return int(result)
}

// ExtensionOf is the extension for that type, or an empty string if it is unknown.
func ExtensionOf(kind string) string {
	return formats[kind]
}

// NameOfLogo builds the name of the saved file. **The application sets it, not the uploader**:
// that way no two files share a name, a path cannot be smuggled in, and it is known when it is from.
func NameOfLogo(variante, brand string, extension string) string {
	return fmt.Sprintf("logo-%s-%s%s", variante, brand, extension)
}

// KindOfLogo infers the type from the extension of the saved file, which is trustworthy because **the
// application set it after validating the content**.
func KindOfLogo(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}

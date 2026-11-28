package services

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

// A real PNG, of whatever size is requested, to test validation with something real.
func pngOf(ancho, alto int) []byte {
	imagen := image.NewRGBA(image.Rect(0, 0, ancho, alto))
	imagen.Set(0, 0, color.RGBA{R: 255, A: 255})

	var output bytes.Buffer
	if err := png.Encode(&output, imagen); err != nil {
		panic(err)
	}

	return output.Bytes()
}

// A real JPEG, of whatever size is requested: the content is really validated, not just its signature.
func jpegOf(ancho, alto int) []byte {
	imagen := image.NewRGBA(image.Rect(0, 0, ancho, alto))
	imagen.Set(0, 0, color.RGBA{G: 255, A: 255})

	var output bytes.Buffer
	if err := jpeg.Encode(&output, imagen, nil); err != nil {
		panic(err)
	}

	return output.Bytes()
}

// A real WebP, 1x1: there is no encoder in the standard library, so its bytes go
// here. An invented WebP would not do: what is validated is that the image can be read.
var webpMin, _ = base64.StdEncoding.DecodeString(
	"UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEAAUAmJaQAA3AA/vuUAAA=",
)

func TestInspectLogoAcceptsTheFourFormats(t *testing.T) {
	cases := []struct {
		name        string
		data        []byte
		contentType string
		extension   string
	}{
		{"png", pngOf(10, 10), "image/png", ".png"},
		{"jpeg", jpegOf(10, 10), "image/jpeg", ".jpg"},
		{"webp", webpMin, "image/webp", ".webp"},
		{
			"svg",
			[]byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="120" height="40"><rect/></svg>`),
			"image/svg+xml",
			".svg",
		},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			logo, err := InspectLogo(bytes.NewReader(caso.data))
			if err != nil {
				t.Fatalf("debería aceptarlo: %v", err)
			}
			if logo.ContentType != caso.contentType {
				t.Fatalf("el tipo es %q y se esperaba %q", logo.ContentType, caso.contentType)
			}
			if logo.Extension != caso.extension {
				t.Fatalf("la extensión es %q y se esperaba %q", logo.Extension, caso.extension)
			}
		})
	}
}

// The content is checked, not the extension: a file with an image name and content that is not one is
// rejected. And the other way around: a PNG with a strange name is accepted, because the application sets the name.
func TestInspectLogoChecksTheContent(t *testing.T) {
	_, err := InspectLogo(strings.NewReader("<?php echo 'hola'; ?>"))
	if !errors.Is(err, ErrLogoFormat) {
		t.Fatalf("se esperaba ErrLogoFormat y llegó %v", err)
	}

	if _, err := InspectLogo(bytes.NewReader(pngOf(4, 4))); err != nil {
		t.Fatalf("un PNG válido debería valer: %v", err)
	}
}

func TestInspectLogoRejectsWhatExceeds(t *testing.T) {
	// Weight: one byte over the limit.
	grande := make([]byte, MaxLogoBytes+1)
	copy(grande, pngOf(2, 2))

	if _, err := InspectLogo(bytes.NewReader(grande)); !errors.Is(err, ErrLogoTooBig) {
		t.Fatalf("se esperaba ErrLogoTooBig y llegó %v", err)
	}

	// Side: a valid image but wider than allowed.
	if _, err := InspectLogo(bytes.NewReader(pngOf(MaxLogoLado+1, 10))); !errors.Is(err, ErrLogoInvalid) {
		t.Fatalf("se esperaba ErrLogoInvalid y llegó %v", err)
	}

	// And an empty file is not an image.
	if _, err := InspectLogo(bytes.NewReader(nil)); !errors.Is(err, ErrLogoInvalid) {
		t.Fatalf("se esperaba ErrLogoInvalid y llegó %v", err)
	}
}

func TestInspectLogoReadsTheSize(t *testing.T) {
	logo, err := InspectLogo(bytes.NewReader(pngOf(300, 120)))
	if err != nil {
		t.Fatalf("no se pudo leer: %v", err)
	}

	if logo.Width != 300 || logo.Height != 120 {
		t.Fatalf("el tamaño es %dx%d y se esperaba 300x120", logo.Width, logo.Height)
	}
}

func TestInspectSiteIconRequiresThirtyTwoPixelsPerSide(t *testing.T) {
	if _, err := InspectSiteIcon(bytes.NewReader(pngOf(31, 64))); !errors.Is(err, ErrSiteIconTooSmall) {
		t.Fatalf("se esperaba ErrSiteIconTooSmall y llegó %v", err)
	}
	icon, err := InspectSiteIcon(bytes.NewReader(pngOf(32, 48)))
	if err != nil {
		t.Fatalf("un icono rectangular de 32x48 debería valer: %v", err)
	}
	if icon.Width != 32 || icon.Height != 48 {
		t.Fatalf("medidas inesperadas: %dx%d", icon.Width, icon.Height)
	}
}

// SVG is measured by its attributes or by its `viewBox`, and one without either is accepted.
func TestSVGMeasurements(t *testing.T) {
	cases := []struct {
		name  string
		svg   string
		ancho int
		alto  int
	}{
		{"con width y height", `<svg width="120" height="40"></svg>`, 120, 40},
		{"con unidades", `<svg width="120px" height="40px"></svg>`, 120, 40},
		{"sólo viewBox", `<svg viewBox="0 0 120 40"></svg>`, 120, 40},
		{"con declaración y comentario", "<?xml version=\"1.0\"?><!-- hecho a mano --><svg width=\"64\" height=\"64\"></svg>", 64, 64},
		{"sin medidas", `<svg></svg>`, 1, 1},
	}

	for _, caso := range cases {
		t.Run(caso.name, func(t *testing.T) {
			ancho, alto, err := medidasOfSVG([]byte(caso.svg))
			if err != nil {
				t.Fatalf("no se pudo medir: %v", err)
			}
			if ancho != caso.ancho || alto != caso.alto {
				t.Fatalf("mide %dx%d y se esperaba %dx%d", ancho, alto, caso.ancho, caso.alto)
			}
		})
	}
}

// An SVG with broken XML is rejected: it cannot be measured, and what is not understood is not accepted.
func TestSVGMeasurementsFailWithBrokenXML(t *testing.T) {
	if _, _, err := medidasOfSVG([]byte("<svg width=\"10\"")); err == nil {
		t.Fatal("un SVG sin cerrar no debería medirse")
	}
}

func TestNameOfLogo(t *testing.T) {
	name := NameOfLogo(VariantLight, "20260924T181500", ".png")

	if name != "logo-light-20260924T181500.png" {
		t.Fatalf("el nombre es %q", name)
	}
	// The application sets the name: it carries nothing from what the uploader sent.
	if strings.Contains(name, "/") || strings.Contains(name, "..") {
		t.Fatalf("el nombre no puede llevar rutas: %q", name)
	}
}

func TestKindOfLogo(t *testing.T) {
	cases := map[string]string{
		"logo-light-1.png":  "image/png",
		"logo-light-1.jpg":  "image/jpeg",
		"logo-light-1.webp": "image/webp",
		"logo-light-1.svg":  "image/svg+xml",
		"logo-light-1.bin":  "application/octet-stream",
	}

	for name, expected := range cases {
		if obtenido := KindOfLogo(name); obtenido != expected {
			t.Fatalf("TipoDeLogo(%q) = %q y se esperaba %q", name, obtenido, expected)
		}
	}
}

package services

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"net/url"
	"os"
	"strings"

	xdraw "golang.org/x/image/draw"
)

const productNameES = "Mesa de ayuda"
const productNameEN = "Help desk"

// ManifestIcon is one installable icon.
type ManifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose,omitempty"`
}

// WebManifest is the installable manifest served before anyone signs in.
type WebManifest struct {
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	Description     string         `json:"description"`
	Lang            string         `json:"lang"`
	Dir             string         `json:"dir"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	ID              string         `json:"id"`
	Display         string         `json:"display"`
	Orientation     string         `json:"orientation"`
	ThemeColor      string         `json:"theme_color"`
	BackgroundColor string         `json:"background_color"`
	Icons           []ManifestIcon `json:"icons"`
}

// ProductName is the installed name for the configured language and environment.
func ProductName(language string, development bool) string {
	name := productNameEN
	if strings.EqualFold(language, "es") {
		name = productNameES
	}
	if development {
		return name + " (dev)"
	}
	return name
}

// Manifest builds the installable manifest from the public brand.
func (s *Service) Manifest() (WebManifest, error) {
	public, err := s.PublicBrand()
	if err != nil {
		return WebManifest{}, err
	}

	name := ProductName(public.Language, public.EnvironmentDevelopment)
	description := "Mesa de ayuda"
	if strings.EqualFold(public.Language, "es") {
		description = "Mesa de ayuda"
	} else {
		description = "Help desk"
	}

	icons := factoryIcons()
	if icon, err := s.SiteIconFor(); err == nil {
		version := url.QueryEscape(public.LogoVersion)
		if icon.ContentType == "image/svg+xml" {
			icons = append([]ManifestIcon{{
				Src: "/api/settings/brand/site-icon?v=" + version, Sizes: "any",
				Type: "image/svg+xml", Purpose: "any",
			}}, icons...)
		} else {
			icons = []ManifestIcon{
				{Src: "/api/settings/brand/site-icon?size=192&v=" + version, Sizes: "192x192", Type: "image/png"},
				{Src: "/api/settings/brand/site-icon?size=512&v=" + version, Sizes: "512x512", Type: "image/png"},
				{Src: "/api/settings/brand/site-icon?size=512&v=" + version, Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
			}
		}
	}

	return WebManifest{
		Name: name, ShortName: name, Description: description,
		Lang: languageCode(public.Language), Dir: "ltr",
		StartURL: "/", Scope: "/", ID: "/", Display: "standalone",
		Orientation: "any", ThemeColor: public.Colors.Light,
		BackgroundColor: "#ffffff", Icons: icons,
	}, nil
}

func factoryIcons() []ManifestIcon {
	return []ManifestIcon{
		{Src: "/pwa/icon-192.png", Sizes: "192x192", Type: "image/png"},
		{Src: "/pwa/icon-512.png", Sizes: "512x512", Type: "image/png"},
		{Src: "/pwa/icon-maskable-512.png", Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
	}
}

func languageCode(language string) string {
	if strings.EqualFold(language, "es") {
		return "es"
	}
	return "en"
}

// SiteIconPNG returns the custom install icon as a square PNG. SVG is returned
// unchanged because the server does not rasterize it.
func (s *Service) SiteIconPNG(size int) ([]byte, string, error) {
	if size <= 0 {
		size = 512
	}
	logo, err := s.SiteIconFor()
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(logo.Path)
	if err != nil {
		return nil, "", err
	}
	if logo.ContentType == "image/svg+xml" {
		return data, logo.ContentType, nil
	}

	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", ErrLogoInvalid
	}
	canvas := image.NewRGBA(image.Rect(0, 0, size, size))
	bounds := source.Bounds()
	scale := math.Min(float64(size)/float64(bounds.Dx()), float64(size)/float64(bounds.Dy()))
	width, height := int(math.Round(float64(bounds.Dx())*scale)), int(math.Round(float64(bounds.Dy())*scale))
	left, top := (size-width)/2, (size-height)/2
	destination := image.Rect(left, top, left+width, top+height)
	draw.Draw(canvas, canvas.Bounds(), image.Transparent, image.Point{}, draw.Src)
	xdraw.ApproxBiLinear.Scale(canvas, destination, source, bounds, xdraw.Over, nil)

	var result bytes.Buffer
	if err := png.Encode(&result, canvas); err != nil {
		return nil, "", err
	}
	return result.Bytes(), "image/png", nil
}

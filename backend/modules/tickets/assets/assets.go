// Package assets embeds the fonts and factory logo used by the generated story PDFs.
package assets

import _ "embed"

// DejaVuSans is the regular font used in the story PDF.
//
//go:embed fonts/DejaVuSans.ttf
var DejaVuSans []byte

// DejaVuSansBold is the bold font used in the story PDF.
//
//go:embed fonts/DejaVuSans-Bold.ttf
var DejaVuSansBold []byte

// LogoLight is the factory logo used for light backgrounds, such as the generated story PDF.
//
//go:embed logo-catalina-support-light.png
var LogoLight []byte

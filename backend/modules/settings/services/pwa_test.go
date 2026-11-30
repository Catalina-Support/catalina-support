package services

import "testing"

func TestProductNameUsesTheConfiguredLanguageAndEnvironment(t *testing.T) {
	cases := []struct {
		language    string
		development bool
		want        string
	}{
		{"es", false, "Mesa de ayuda"},
		{"es", true, "Mesa de ayuda (dev)"},
		{"en", false, "Help desk"},
		{"en", true, "Help desk (dev)"},
		{"", false, "Help desk"},
	}
	for _, c := range cases {
		if got := ProductName(c.language, c.development); got != c.want {
			t.Fatalf("ProductName(%q, %v) = %q, want %q", c.language, c.development, got, c.want)
		}
	}
}

func TestFactoryManifestIconsAreInstallableSizes(t *testing.T) {
	icons := factoryIcons()
	if len(icons) != 3 {
		t.Fatalf("icons = %+v", icons)
	}
	if icons[0].Sizes != "192x192" || icons[1].Sizes != "512x512" || icons[2].Purpose != "maskable" {
		t.Fatalf("unexpected install icons: %+v", icons)
	}
}

package migrations

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverOnlyStrictProductionMigrationsInFeaturePatchOrder(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"v1.0.sql": "SELECT 10", "v1.10.sql": "SELECT 10", "v2.0.sql": "SELECT 20",
		"v1.0_seed_en.sql": "DELETE FROM users", "v1.0_seed_es.sql": "DELETE FROM users",
		"notes.sql": "SELECT 1",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := discover(dir, semver{2, 0})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[0].name != "v1.0.sql" || files[1].name != "v1.10.sql" || files[2].name != "v2.0.sql" {
		t.Fatalf("unexpected files: %#v", files)
	}
}

func TestDiscoverRejectsMigrationNewerThanApplication(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "v2.0.sql"), []byte("SELECT 1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := discover(dir, semver{1, 0}); err == nil {
		t.Fatal("expected future migration error")
	}
}

func TestDiscoverRejectsInvalidVersionedFilename(t *testing.T) {
	for _, name := range []string{"v1.0.0.sql", "v1.sql", "v1.01.sql"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("SELECT 1"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := discover(dir, semver{1, 1}); err == nil {
			t.Fatalf("expected invalid filename error for %s", name)
		}
	}
}

func TestValidateHistoryAllowsOnlyCurrentDevelopmentChecksumChange(t *testing.T) {
	files := []migration{{version: semver{1, 0}, name: "v1.0.sql", checksum: "new"}}
	if err := validateHistory(map[string]string{"1.0": "old"}, files, semver{1, 0}, true); err != nil {
		t.Fatal(err)
	}
	if err := validateHistory(map[string]string{"1.0": "old"}, files, semver{1, 0}, false); err == nil {
		t.Fatal("published checksum change must fail")
	}
}

func TestParseVersionIsStrictFeaturePatch(t *testing.T) {
	for _, invalid := range []string{"1", "1.0.0", "v1.0", "1.01", "1.0-beta"} {
		if _, err := parseVersion(invalid); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
	if got := mustVersion("1.10").String(); got != "1.10" {
		t.Fatalf("version = %q", got)
	}
}

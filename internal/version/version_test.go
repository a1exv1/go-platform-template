package version_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/a1exv1/go-platform-template/internal/semver"
	"github.com/a1exv1/go-platform-template/internal/version"
)

// Версия в коде не отстаёт от CHANGELOG: равна верхнему выпущенному разделу,
// а если в [Unreleased] есть записи — может быть выше него.
func TestVersionMatchesChangelog(t *testing.T) {
	data, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := semver.Compare(version.Version, version.Version); err != nil {
		t.Fatalf("Version: %v", err)
	}
	m := regexp.MustCompile(`(?m)^## \[(\d+\.\d+\.\d+)\]`).FindSubmatch(data)
	if m == nil {
		return // выпусков ещё нет
	}
	top := "v" + string(m[1])
	c, err := semver.Compare(version.Version, top)
	if err != nil {
		t.Fatal(err)
	}
	unreleased := regexp.MustCompile(`(?s)## \[Unreleased\]\s*(.*?)\n## \[`).FindSubmatch(data)
	hasUnreleased := unreleased != nil && len(unreleased[1]) > 0
	switch {
	case c < 0:
		t.Fatalf("Version %s ниже выпущенной %s", version.Version, top)
	case c > 0 && !hasUnreleased:
		t.Fatalf("Version %s выше %s, а раздел [Unreleased] пуст", version.Version, top)
	}
}

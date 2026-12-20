package semver_test

import (
	"testing"

	"github.com/a1exv1/go-platform-template/internal/semver"
)

func TestCompareOrder(t *testing.T) {
	// Каждая следующая версия строго больше предыдущей.
	order := []string{
		"v0.1.0",
		"v0.1.1-0.20261201000000-abcdef123456",
		"v0.1.1-rc.1",
		"v0.1.1-rc.2",
		"v0.1.1-rc.10",
		"v0.1.1",
		"v0.2.0",
		"v0.10.0",
		"v1.0.0",
	}
	for i := range order {
		for j := range order {
			got, err := semver.Compare(order[i], order[j])
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got != want {
				t.Errorf("Compare(%s, %s) = %d, нужно %d", order[i], order[j], got, want)
			}
		}
	}
}

func TestCompareIgnoresBuild(t *testing.T) {
	if c, err := semver.Compare("v1.2.3+a", "v1.2.3+b"); err != nil || c != 0 {
		t.Fatalf("got %d, %v", c, err)
	}
}

func TestInvalid(t *testing.T) {
	for _, s := range []string{"", "1.2.3", "v1.2", "v1.2.3.4", "v01.2.3", "v1.2.x", "v1.2.3-", "v1.2.3-a..b", "main"} {
		if semver.Valid(s) {
			t.Errorf("%q принята", s)
		}
		if _, err := semver.Compare(s, "v1.0.0"); err == nil {
			t.Errorf("Compare(%q) без ошибки", s)
		}
	}
}

func TestMax(t *testing.T) {
	got, err := semver.Max("v0.6.0", "v0.10.0")
	if err != nil || got != "v0.10.0" {
		t.Fatalf("got %q, %v", got, err)
	}
}

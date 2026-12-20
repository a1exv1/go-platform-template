// Package semver сравнивает версии вида vX.Y.Z[-pre][+build] по правилам
// SemVer 2.0.0. Псевдоверсии Go — частный случай предвыпуска.
package semver

import (
	"fmt"
	"strconv"
	"strings"
)

type version struct {
	num [3]uint64
	pre []string
}

func parse(s string) (version, error) {
	var v version
	rest, ok := strings.CutPrefix(s, "v")
	if !ok {
		return v, fmt.Errorf("версия %q: нужен вид vX.Y.Z", s)
	}
	rest, _, _ = strings.Cut(rest, "+")
	core, pre, hasPre := strings.Cut(rest, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, fmt.Errorf("версия %q: нужен вид vX.Y.Z", s)
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil || (len(p) > 1 && p[0] == '0') {
			return v, fmt.Errorf("версия %q: нужен вид vX.Y.Z", s)
		}
		v.num[i] = n
	}
	if hasPre {
		if pre == "" {
			return v, fmt.Errorf("версия %q: пустой предвыпуск", s)
		}
		v.pre = strings.Split(pre, ".")
		for _, id := range v.pre {
			if id == "" {
				return v, fmt.Errorf("версия %q: пустая часть предвыпуска", s)
			}
		}
	}
	return v, nil
}

// Valid сообщает, разбирается ли версия.
func Valid(s string) bool {
	_, err := parse(s)
	return err == nil
}

// Compare возвращает -1, 0 или 1, если a меньше, равна или больше b.
func Compare(a, b string) (int, error) {
	va, err := parse(a)
	if err != nil {
		return 0, err
	}
	vb, err := parse(b)
	if err != nil {
		return 0, err
	}
	for i := range va.num {
		if va.num[i] != vb.num[i] {
			if va.num[i] < vb.num[i] {
				return -1, nil
			}
			return 1, nil
		}
	}
	return comparePre(va.pre, vb.pre), nil
}

// Max возвращает большую из двух версий.
func Max(a, b string) (string, error) {
	c, err := Compare(a, b)
	if err != nil {
		return "", err
	}
	if c < 0 {
		return b, nil
	}
	return a, nil
}

func comparePre(a, b []string) int {
	switch {
	case len(a) == 0 && len(b) == 0:
		return 0
	case len(a) == 0:
		return 1 // выпуск старше предвыпуска
	case len(b) == 0:
		return -1
	}
	for i := 0; i < len(a) && i < len(b); i++ {
		if c := compareIdent(a[i], b[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	}
	return 0
}

func compareIdent(a, b string) int {
	na, errA := strconv.ParseUint(a, 10, 64)
	nb, errB := strconv.ParseUint(b, 10, 64)
	switch {
	case errA == nil && errB == nil:
		switch {
		case na < nb:
			return -1
		case na > nb:
			return 1
		}
		return 0
	case errA == nil:
		return -1 // число младше строки
	case errB == nil:
		return 1
	}
	return strings.Compare(a, b)
}

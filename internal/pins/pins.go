// Package pins выравнивает закрепления-нижние границы перед слиянием: версии,
// которые в сервисе поднимает Renovate (например, версия общего CI). Формат
// строк описан в данных шаблона (pins.yaml); пакет его не знает.
package pins

import (
	"fmt"
	"io/fs"
	"regexp"

	"go.yaml.in/yaml/v4"

	"github.com/a1exv1/go-platform-template/internal/semver"
)

// File — описание закреплений в данных шаблона.
const File = "pins.yaml"

type pin struct {
	Name    string `yaml:"name"`
	Pattern string `yaml:"pattern"`
	re      *regexp.Regexp
}

// Set — закрепления шаблона.
type Set struct {
	pins []pin
}

// Load читает pins.yaml. У каждого выражения ровно одна группа — версия.
func Load(fsys fs.FS) (*Set, error) {
	data, err := fs.ReadFile(fsys, File)
	if err != nil {
		return nil, fmt.Errorf("данные шаблона: %w", err)
	}
	var raw struct {
		Pins []pin `yaml:"pins"`
	}
	if err := yaml.Load(data, &raw, yaml.WithKnownFields()); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	for i := range raw.Pins {
		p := &raw.Pins[i]
		re, err := regexp.Compile(p.Pattern)
		if err != nil {
			return nil, fmt.Errorf("%s: закрепление %s: %w", File, p.Name, err)
		}
		if re.NumSubexp() != 1 {
			return nil, fmt.Errorf("%s: закрепление %s: в выражении нужна ровно одна группа — версия", File, p.Name)
		}
		p.re = re
	}
	return &Set{pins: raw.Pins}, nil
}

// Matches возвращает имена закреплений, под выражения которых подходит текст.
func (s *Set) Matches(data []byte) []string {
	var names []string
	for _, p := range s.pins {
		if p.re.Match(data) {
			names = append(names, p.Name)
		}
	}
	return names
}

// Align готовит базу и новое к слиянию с текущим файлом сервиса. Версия в базе
// заменяется версией сервиса, в новом — наибольшей из версий сервиса и
// шаблона. Так слияние не понижает версию и не даёт конфликта на строке,
// которую поднял Renovate.
func (s *Set) Align(base, next, current []byte) (alignedBase, alignedNext []byte, err error) {
	for _, p := range s.pins {
		cur, err := versions(p, current)
		if err != nil {
			return nil, nil, err
		}
		nxt, err := versions(p, next)
		if err != nil {
			return nil, nil, err
		}
		if len(cur) == 0 || len(nxt) == 0 {
			continue
		}
		bas, err := versions(p, base)
		if err != nil {
			return nil, nil, err
		}
		curMax, err := maxOf(cur)
		if err != nil {
			return nil, nil, err
		}
		// Вхождения сопоставляются по порядку, если их число совпадает;
		// иначе берётся наибольшая версия сервиса.
		at := func(list []string, i int) string {
			if len(list) == len(cur) {
				return cur[i]
			}
			return curMax
		}
		base = replace(p, base, func(i int, _ string) string { return at(bas, i) })
		var failed error
		next = replace(p, next, func(i int, v string) string {
			m, err := semver.Max(at(nxt, i), v)
			if err != nil {
				failed = err
				return v
			}
			return m
		})
		if failed != nil {
			return nil, nil, failed
		}
	}
	return base, next, nil
}

func versions(p pin, data []byte) ([]string, error) {
	var out []string
	for _, m := range p.re.FindAllSubmatch(data, -1) {
		v := string(m[1])
		if !semver.Valid(v) {
			return nil, fmt.Errorf("закрепление %s: %q — не версия vX.Y.Z", p.Name, v)
		}
		out = append(out, v)
	}
	return out, nil
}

func maxOf(list []string) (string, error) {
	best := list[0]
	for _, v := range list[1:] {
		m, err := semver.Max(best, v)
		if err != nil {
			return "", err
		}
		best = m
	}
	return best, nil
}

// replace заменяет версию в каждом вхождении результатом fn(номер, версия).
func replace(p pin, data []byte, fn func(i int, version string) string) []byte {
	var out []byte
	last := 0
	for i, loc := range p.re.FindAllSubmatchIndex(data, -1) {
		out = append(out, data[last:loc[2]]...)
		out = append(out, fn(i, string(data[loc[2]:loc[3]]))...)
		last = loc[3]
	}
	return append(out, data[last:]...)
}

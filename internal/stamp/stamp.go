// Package stamp читает и пишет штамп сервиса .platform.yaml: версию шаблона,
// набор возможностей и хеши файлов платформы.
package stamp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v4"

	"github.com/a1exv1/go-platform-template/internal/semver"
)

// File — путь штампа в корне сервиса.
const File = ".platform.yaml"

// Base — имя возможности, которая включена всегда и в штамп не пишется.
const Base = "base"

// Feature — возможность сервиса.
type Feature struct {
	Name     string `yaml:"name"`
	Detached bool   `yaml:"detached,omitempty"`
}

// Stamp — содержимое .platform.yaml.
type Stamp struct {
	Template      string            `yaml:"template"`
	Module        string            `yaml:"module"`
	Name          string            `yaml:"name"`
	CI            string            `yaml:"ci"`
	Features      []Feature         `yaml:"features"`
	PlatformFiles map[string]string `yaml:"platform_files"`
}

var hashRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Parse разбирает штамп и проверяет его поля. Ошибка называет поле.
func Parse(data []byte) (*Stamp, error) {
	var s Stamp
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("%s: файл пуст, нет поля template", File)
	}
	if err := yaml.Load(data, &s, yaml.WithKnownFields()); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	if err := s.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	return &s, nil
}

func (s *Stamp) validate() error {
	if s.Template == "" {
		return fmt.Errorf("нет поля template")
	}
	if !semver.Valid(s.Template) {
		return fmt.Errorf("поле template: %q — не версия vX.Y.Z", s.Template)
	}
	if s.Module == "" {
		return fmt.Errorf("нет поля module")
	}
	if s.Name == "" {
		return fmt.Errorf("нет поля name")
	}
	if s.CI != "github" && s.CI != "gitlab" {
		return fmt.Errorf("поле ci: %q; допустимо github или gitlab", s.CI)
	}
	seen := map[string]bool{}
	for i, f := range s.Features {
		switch {
		case f.Name == "":
			return fmt.Errorf("поле features[%d]: нет name", i)
		case f.Name == Base:
			return fmt.Errorf("поле features: %s включена всегда и в штамп не пишется", Base)
		case seen[f.Name]:
			return fmt.Errorf("поле features: возможность %s указана дважды", f.Name)
		}
		seen[f.Name] = true
	}
	for p, h := range s.PlatformFiles {
		if !hashRe.MatchString(h) {
			return fmt.Errorf("поле platform_files[%s]: нужен sha256 из 64 шестнадцатеричных цифр", p)
		}
	}
	return nil
}

// Has сообщает, есть ли возможность в штампе.
func (s *Stamp) Has(name string) bool {
	return slices.ContainsFunc(s.Features, func(f Feature) bool { return f.Name == name })
}

// Names возвращает имена возможностей в порядке штампа.
func (s *Stamp) Names() []string {
	out := make([]string, 0, len(s.Features))
	for _, f := range s.Features {
		out = append(out, f.Name)
	}
	return out
}

// Detached возвращает имена отсоединённых возможностей.
func (s *Stamp) Detached() []string {
	var out []string
	for _, f := range s.Features {
		if f.Detached {
			out = append(out, f.Name)
		}
	}
	return out
}

// Bytes возвращает текст штампа. Порядок ключей фиксирован, файлы платформы
// отсортированы по пути: повторная запись не даёт изменений.
func (s *Stamp) Bytes() []byte {
	var b bytes.Buffer
	b.WriteString("# Пишет go-platform. Руками не редактируется.\n")
	fmt.Fprintf(&b, "template: %s\n", scalar(s.Template))
	fmt.Fprintf(&b, "module: %s\n", scalar(s.Module))
	fmt.Fprintf(&b, "name: %s\n", scalar(s.Name))
	fmt.Fprintf(&b, "ci: %s\n", scalar(s.CI))
	if len(s.Features) == 0 {
		b.WriteString("features: []\n")
	} else {
		b.WriteString("features:\n")
		for _, f := range s.Features {
			fmt.Fprintf(&b, "  - name: %s\n", scalar(f.Name))
			if f.Detached {
				b.WriteString("    detached: true\n")
			}
		}
	}
	if len(s.PlatformFiles) == 0 {
		b.WriteString("platform_files: {}\n")
	} else {
		b.WriteString("platform_files:\n")
		paths := make([]string, 0, len(s.PlatformFiles))
		for p := range s.PlatformFiles {
			paths = append(paths, p)
		}
		slices.Sort(paths)
		for _, p := range paths {
			fmt.Fprintf(&b, "  %s: %s\n", scalar(p), s.PlatformFiles[p])
		}
	}
	return b.Bytes()
}

var plainRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)

// reserved — простые скаляры, которые YAML прочёл бы не как строку.
var reserved = map[string]bool{"true": true, "false": true, "null": true, "yes": true, "no": true, "on": true, "off": true}

// scalar пишет строку как есть, если YAML прочтёт её строкой, иначе — в кавычках.
func scalar(s string) string {
	if plainRe.MatchString(s) && !reserved[s] {
		if _, err := strconv.ParseFloat(s, 64); err != nil {
			return s
		}
	}
	return strconv.Quote(s)
}

// Hash возвращает sha256 содержимого в шестнадцатеричном виде.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Package templatedata содержит данные шаблона сервиса: возможности, шаблоны
// сгенерированных файлов и общие значения. Данные встроены в генератор:
// версия генератора целиком определяет результат.
package templatedata

import "embed"

// FS — данные шаблона. Префикс all: нужен ради файлов, имена которых
// начинаются с точки.
//
//go:embed template.yaml pins.yaml renames.yaml all:gen all:features
var FS embed.FS

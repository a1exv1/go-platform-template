// Package yamlmerge собирает один YAML-файл из частей: словари сливаются
// вглубь, списки дописываются. Формата итогового файла пакет не знает.
package yamlmerge

import (
	"bytes"
	"fmt"

	"go.yaml.in/yaml/v4"
)

// Header — первая строка собранного файла.
const Header = "# Собирается go-platform из частей возможностей. Не редактировать.\n"

// Part — одна часть и её источник (для сообщений об ошибках).
type Part struct {
	Source string
	Data   []byte
}

// Merge сливает части по порядку. Ключи словаря идут в порядке первого
// появления. Разные скаляры по одному ключу — ошибка с путём ключа и обоими
// источниками. Если все части пусты, результат nil.
func Merge(parts []Part) ([]byte, error) {
	var root *yaml.Node
	origin := map[*yaml.Node]string{}
	for _, p := range parts {
		if blank(p.Data) {
			continue
		}
		var doc yaml.Node
		if err := yaml.Load(p.Data, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Source, err)
		}
		node := &doc
		if doc.Kind == yaml.DocumentNode {
			if len(doc.Content) == 0 {
				continue
			}
			node = doc.Content[0]
		}
		if node.Kind == 0 || (node.Kind == yaml.ScalarNode && node.Tag == "!!null") {
			continue
		}
		if node.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s: на верхнем уровне нужен словарь", p.Source)
		}
		mark(node, p.Source, origin)
		if root == nil {
			root = node
			continue
		}
		if err := merge(root, node, "", origin); err != nil {
			return nil, err
		}
	}
	if root == nil {
		return nil, nil
	}
	body, err := yaml.Dump(root, yaml.WithIndent(2))
	if err != nil {
		return nil, fmt.Errorf("запись YAML: %w", err)
	}
	return append([]byte(Header), bytes.TrimLeft(body, "\n")...), nil
}

// blank сообщает, что в части нет ничего, кроме пустых строк и комментариев.
func blank(data []byte) bool {
	for line := range bytes.Lines(data) {
		if t := bytes.TrimSpace(line); len(t) > 0 && t[0] != '#' {
			return false
		}
	}
	return true
}

func mark(n *yaml.Node, source string, origin map[*yaml.Node]string) {
	origin[n] = source
	for _, c := range n.Content {
		mark(c, source, origin)
	}
}

func merge(dst, src *yaml.Node, path string, origin map[*yaml.Node]string) error {
	switch {
	case dst.Kind == yaml.MappingNode && src.Kind == yaml.MappingNode:
		for i := 0; i+1 < len(src.Content); i += 2 {
			key, val := src.Content[i], src.Content[i+1]
			sub := path + "." + key.Value
			if path == "" {
				sub = key.Value
			}
			if old := lookup(dst, key.Value); old != nil {
				if err := merge(old, val, sub, origin); err != nil {
					return err
				}
				continue
			}
			dst.Content = append(dst.Content, key, val)
		}
		return nil
	case dst.Kind == yaml.SequenceNode && src.Kind == yaml.SequenceNode:
		dst.Content = append(dst.Content, src.Content...)
		return nil
	case dst.Kind == yaml.ScalarNode && src.Kind == yaml.ScalarNode && dst.Value == src.Value && dst.Tag == src.Tag:
		return nil
	}
	return fmt.Errorf("ключ %s задан по-разному в %s и в %s", path, origin[dst], origin[src])
}

func lookup(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/a1exv1/go-platform-template/internal/apply"
	"github.com/a1exv1/go-platform-template/internal/feature"
	"github.com/a1exv1/go-platform-template/internal/merge"
	"github.com/a1exv1/go-platform-template/internal/pins"
	"github.com/a1exv1/go-platform-template/internal/render"
	"github.com/a1exv1/go-platform-template/internal/semver"
	"github.com/a1exv1/go-platform-template/internal/stamp"
	"github.com/a1exv1/go-platform-template/internal/tree"
	"github.com/a1exv1/go-platform-template/internal/version"
)

// binDirEnv — каталог с готовыми генераторами других версий (файлы
// go-platform@vX.Y.Z). Без него версия запускается через go run.
const binDirEnv = "GO_PLATFORM_BIN_DIR"

// changeFlags — общие флаги команд, меняющих сервис.
type changeFlags struct {
	dir        string
	offline    bool
	allowDirty bool
}

func (c *changeFlags) register(f *flag.FlagSet) {
	f.StringVar(&c.dir, "dir", ".", "")
	f.BoolVar(&c.offline, "offline", false, "")
	f.BoolVar(&c.allowDirty, "allow-dirty", false, "")
}

// runCommand — как запустить генератор версии ver.
func (a *app) runCommand(ver string) string {
	return fmt.Sprintf("go run %s/cmd/go-platform@%s", version.Module, ver)
}

func (a *app) cmdAdd(ctx context.Context, args []string) error {
	var cf changeFlags
	var withRequires bool
	names, err := a.flags("add", args, func(f *flag.FlagSet) {
		cf.register(f)
		f.BoolVar(&withRequires, "with-requires", false, "")
	})
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return usagef("нужно имя возможности; список — команда features")
	}
	st, err := readStamp(cf.dir)
	if err != nil {
		return err
	}
	if st.Template != a.version {
		return fmt.Errorf("сервис создан из шаблона %s, а генератор — %s; запустите «%s add …» или сначала обновите сервис командой upgrade",
			st.Template, a.version, a.runCommand(st.Template))
	}
	set, err := feature.Load(a.fsys)
	if err != nil {
		return err
	}
	for _, n := range names {
		switch {
		case n == stamp.Base:
			return fmt.Errorf("возможность %s есть в каждом сервисе", stamp.Base)
		case st.Has(n):
			return fmt.Errorf("возможность %s в сервисе уже есть", n)
		}
	}
	added := names
	if withRequires {
		added = nil
		for _, n := range set.Closure(names) {
			if !st.Has(n) && n != stamp.Base {
				added = append(added, n)
			}
		}
	}
	spec := render.SpecOf(st)
	next := spec
	next.Features = slices.Concat(spec.Features, added)

	base, err := render.Render(a.fsys, a.version, spec)
	if err != nil {
		return fmt.Errorf("штамп сервиса: %w", err)
	}
	target, err := render.Render(a.fsys, a.version, next)
	if err != nil {
		var miss *feature.MissingError
		if errors.As(err, &miss) {
			return fmt.Errorf("%w; добавьте их той же командой или укажите --with-requires", err)
		}
		return err
	}
	return a.change(ctx, cf, change{
		base: base.Tree, baseStamp: base.Stamp, next: target,
		baseLabel: "шаблон " + a.version,
		nextLabel: "шаблон " + a.version + " + " + strings.Join(added, ", "),
		done:      "Добавлено: " + strings.Join(added, ", ") + ".",
		notes:     added,
	})
}

func (a *app) cmdUpgrade(ctx context.Context, args []string) error {
	var cf changeFlags
	var to string
	pos, err := a.flags("upgrade", args, func(f *flag.FlagSet) {
		cf.register(f)
		f.StringVar(&to, "to", "", "")
	})
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return usagef("у команды нет аргументов; версия задаётся флагом --to")
	}
	if to == "" {
		to = a.version
	}
	if !semver.Valid(to) {
		return usagef("--to %q: нужна версия vX.Y.Z", to)
	}
	st, err := readStamp(cf.dir)
	if err != nil {
		return err
	}
	// Версию шаблона создаёт только генератор этой версии.
	if to != a.version {
		return a.delegate(ctx, to, args)
	}
	switch c, err := semver.Compare(st.Template, a.version); {
	case err != nil:
		return err
	case c == 0:
		fmt.Fprintf(a.stdout, "Сервис уже на версии шаблона %s.\n", a.version)
		return nil
	case c > 0:
		return fmt.Errorf("сервис на версии шаблона %s, она новее генератора %s; понижение версии не поддерживается", st.Template, a.version)
	}

	spec := render.SpecOf(st)
	renamed, err := a.rename(st)
	if err != nil {
		return err
	}
	spec.Features, spec.Detached = nil, nil
	for _, f := range st.Features {
		spec.Features = append(spec.Features, renamed[f.Name])
		if f.Detached {
			spec.Detached = append(spec.Detached, renamed[f.Name])
		}
	}
	target, err := render.Render(a.fsys, a.version, spec)
	if err != nil {
		var miss *feature.MissingError
		if errors.As(err, &miss) {
			return fmt.Errorf("в шаблоне %s: %w; сначала добавьте их командой «%s add …», затем повторите upgrade",
				a.version, err, a.runCommand(st.Template))
		}
		return fmt.Errorf("шаблон %s: %w; если возможность удалена из шаблона, уберите её из сервиса и из %s вручную (см. CHANGELOG шаблона)", a.version, err, stamp.File)
	}

	baseDir, cleanup, err := a.other(ctx, a, st.Template, st.Bytes())
	if err != nil {
		return err
	}
	defer cleanup()
	baseTree, baseStamp, err := loadTree(baseDir, renamed)
	if err != nil {
		return fmt.Errorf("чистая генерация версии %s: %w", st.Template, err)
	}
	return a.change(ctx, cf, change{
		base: baseTree, baseStamp: baseStamp, next: target,
		baseLabel: "шаблон " + st.Template, nextLabel: "шаблон " + a.version,
		done: fmt.Sprintf("Сервис обновлён: шаблон %s → %s.", st.Template, a.version),
	})
}

// delegate запускает генератор другой версии с теми же аргументами.
func (a *app) delegate(ctx context.Context, ver string, args []string) error {
	name, prefix := otherGenerator(ver)
	out, err := a.run.Run(ctx, "", nil, name, append(prefix, append([]string{"upgrade"}, args...)...)...)
	fmt.Fprint(a.stdout, string(out))
	if err != nil {
		return errReported
	}
	return nil
}

// otherGenerator возвращает команду запуска генератора версии ver.
func otherGenerator(ver string) (name string, args []string) {
	if dir := os.Getenv(binDirEnv); dir != "" {
		bin := filepath.Join(dir, "go-platform@"+ver)
		if _, err := os.Stat(bin); err == nil { //nolint:gosec // G703: каталог генераторов задаёт пользователь переменной окружения
			return bin, nil
		}
	}
	return "go", []string{"run", version.Module + "/cmd/go-platform@" + ver}
}

// renderOther получает чистую генерацию версии ver по штампу: её делает
// генератор этой версии командой render (замороженный контракт). Владельцы
// файлов лежат рядом с каталогом генерации: ownersFile.
func renderOther(ctx context.Context, a *app, ver string, stampData []byte) (string, func(), error) {
	tmp, err := os.MkdirTemp("", "go-platform-base-*")
	if err != nil {
		return "", nil, fmt.Errorf("временный каталог: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	stampFile := filepath.Join(tmp, "stamp.yaml")
	if err := os.WriteFile(stampFile, stampData, 0o600); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("временный штамп: %w", err)
	}
	out := filepath.Join(tmp, "tree")
	name, prefix := otherGenerator(ver)
	if output, err := a.run.Run(ctx, tmp, nil, name, append(prefix, "render", "--stamp", stampFile, "--out", out, "--owners", ownersFile(out))...); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("генератор версии %s: %w\n%s", ver, err, strings.TrimSpace(string(output)))
	}
	return out, cleanup, nil
}

// ownersFile — файл владельцев рядом с каталогом генерации dir.
func ownersFile(dir string) string { return dir + ".owners.json" }

// loadTree читает дерево, записанное командой render, и владельцев его
// файлов. renamed переводит имена возможностей той версии в нынешние.
func loadTree(dir string, renamed map[string]string) (*tree.Tree, *stamp.Stamp, error) {
	data, err := os.ReadFile(ownersFile(dir)) //nolint:gosec // G304: файл временного каталога генерации
	if err != nil {
		return nil, nil, fmt.Errorf("владельцы файлов: %w", err)
	}
	owners := map[string]owner{}
	if err := json.Unmarshal(data, &owners); err != nil {
		return nil, nil, fmt.Errorf("владельцы файлов: %w", err)
	}
	t := tree.New()
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err //nolint:wrapcheck // пути внутри одного каталога
		}
		data, err := os.ReadFile(p) //nolint:gosec // G304: файл временного каталога генерации
		if err != nil {
			return err //nolint:wrapcheck // ошибка называет файл
		}
		rel = filepath.ToSlash(rel)
		o, ok := owners[rel]
		if !ok {
			return fmt.Errorf("у файла %s нет записи о владельце", rel)
		}
		if name, ok := renamed[o.Feature]; ok {
			o.Feature = name
		}
		return t.Add(tree.File{Path: rel, Data: data, Class: o.Class, Feature: o.Feature})
	})
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // вызывающий называет версию
	}
	f, ok := t.Get(stamp.File)
	if !ok {
		return nil, nil, fmt.Errorf("в генерации нет %s", stamp.File)
	}
	st, err := stamp.Parse(f.Data)
	if err != nil {
		return nil, nil, err
	}
	return t, st, nil
}

// rename переводит имена возможностей штампа по renames.yaml: возможность,
// переименованная между версией сервиса и версией генератора, получает новое
// имя. Переименования применяются по возрастанию версии.
func (a *app) rename(st *stamp.Stamp) (map[string]string, error) {
	data, err := fs.ReadFile(a.fsys, "renames.yaml")
	if err != nil {
		return nil, fmt.Errorf("данные шаблона: %w", err)
	}
	type entry struct {
		From  string `yaml:"from"`
		To    string `yaml:"to"`
		Since string `yaml:"since"`
	}
	var raw struct {
		Renames []entry `yaml:"renames"`
	}
	if err := yaml.Load(data, &raw, yaml.WithKnownFields()); err != nil {
		return nil, fmt.Errorf("renames.yaml: %w", err)
	}
	var applicable []entry
	for _, r := range raw.Renames {
		after, err := semver.Compare(r.Since, st.Template)
		if err != nil {
			return nil, fmt.Errorf("renames.yaml: %w", err)
		}
		notLater, err := semver.Compare(r.Since, a.version)
		if err != nil {
			return nil, fmt.Errorf("renames.yaml: %w", err)
		}
		if after > 0 && notLater <= 0 {
			applicable = append(applicable, r)
		}
	}
	slices.SortStableFunc(applicable, func(x, y entry) int {
		c, _ := semver.Compare(x.Since, y.Since) // версии проверены выше
		return c
	})
	names := map[string]string{}
	for _, f := range st.Features {
		names[f.Name] = f.Name
	}
	for _, r := range applicable {
		for orig, cur := range names {
			if cur == r.From {
				names[orig] = r.To
			}
		}
	}
	return names, nil
}

type change struct {
	base      *tree.Tree
	baseStamp *stamp.Stamp
	next      *render.Result
	baseLabel string
	nextLabel string
	done      string
	notes     []string // возможности, чьи подсказки автору печатаются после записи
}

// change сливает две генерации с рабочей копией и записывает результат.
func (a *app) change(ctx context.Context, cf changeFlags, c change) error {
	if err := a.guard(ctx, cf.dir, cf.allowDirty); err != nil {
		return err
	}
	pinSet, err := pins.Load(a.fsys)
	if err != nil {
		return err
	}
	plan, err := merge.Merge(ctx, merge.Input{
		Dir: cf.dir, Base: c.base, BaseStamp: c.baseStamp, Next: c.next,
		Pins: pinSet, BaseLabel: c.baseLabel, NextLabel: c.nextLabel,
	})
	if err != nil {
		return err
	}
	if err := apply.Apply(cf.dir, plan.Plan); err != nil {
		return err
	}
	fmt.Fprintln(a.stdout, c.done)
	for _, group := range []struct {
		title string
		paths []string
	}{{"создано", plan.Created}, {"изменено", plan.Updated}, {"удалено", plan.Removed}} {
		for _, p := range group.paths {
			fmt.Fprintf(a.stdout, "  %s: %s\n", group.title, p)
		}
	}
	if len(plan.Conflicts) > 0 {
		fmt.Fprintln(a.stdout, "Разберите руками:")
		for _, cf := range plan.Conflicts {
			fmt.Fprintf(a.stdout, "  %s — %s\n", cf.Path, cf.Reason)
		}
		fmt.Fprintln(a.stdout, "После этого выполните: go mod download, task --trusted-hosts github.com generate, go mod tidy.")
		return errReported
	}
	if err := a.postSteps(ctx, cf.dir, cf.offline); err != nil {
		return err
	}
	if len(c.notes) > 0 {
		var feats []*feature.Feature
		for _, f := range c.next.Features {
			if slices.Contains(c.notes, f.Name) {
				feats = append(feats, f)
			}
		}
		fmt.Fprintln(a.stdout, "Что дописать:")
		a.printNotes(feats)
	}
	return nil
}

// guard проверяет рабочую копию перед записью. С флагом --allow-dirty вне git
// печатает предупреждение: отката там нет.
func (a *app) guard(ctx context.Context, dir string, allowDirty bool) error {
	if !allowDirty {
		return a.requireClean(ctx, dir)
	}
	if !a.insideGit(ctx, dir) {
		fmt.Fprintln(a.stderr, "Предупреждение: каталог сервиса не под git — изменения генератора будет не отличить от ваших и не отменить.")
	}
	return nil
}

func (a *app) insideGit(ctx context.Context, dir string) bool {
	out, err := a.run.Run(ctx, dir, nil, "git", "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// requireClean отказывает, если каталог сервиса не под git или в нём есть
// незакоммиченные изменения: после слияния их было бы не отличить от правок
// генератора, а запись — не отменить.
func (a *app) requireClean(ctx context.Context, dir string) error {
	if !a.insideGit(ctx, dir) {
		return errors.New("каталог сервиса не под git: изменения генератора будет не отличить и не отменить; выполните git init и закоммитьте сервис или повторите с флагом --allow-dirty")
	}
	out, err := a.run.Run(ctx, dir, nil, "git", "status", "--porcelain", "--", ".")
	if err != nil {
		return fmt.Errorf("git status: %w", err)
	}
	if strings.TrimSpace(string(out)) != "" {
		return errors.New("в рабочей копии есть незакоммиченные изменения; закоммитьте их или повторите с флагом --allow-dirty")
	}
	return nil
}

func (a *app) cmdDetach(ctx context.Context, args []string) error {
	var dir string
	var allowDirty bool
	names, err := a.flags("detach", args, func(f *flag.FlagSet) {
		f.StringVar(&dir, "dir", ".", "")
		f.BoolVar(&allowDirty, "allow-dirty", false, "")
	})
	if err != nil {
		return err
	}
	if len(names) != 1 {
		return usagef("нужно имя одной возможности")
	}
	name := names[0]
	st, err := readStamp(dir)
	if err != nil {
		return err
	}
	switch {
	case name == stamp.Base:
		return fmt.Errorf("возможность %s отсоединить нельзя: на ней стоит сборка сервиса", stamp.Base)
	case !st.Has(name):
		return fmt.Errorf("возможности %s в сервисе нет", name)
	case slices.Contains(st.Detached(), name):
		return fmt.Errorf("возможность %s уже отсоединена", name)
	case st.Template != a.version:
		return fmt.Errorf("сервис создан из шаблона %s, а генератор — %s; запустите «%s detach %s»", st.Template, a.version, a.runCommand(st.Template), name)
	}
	if err := a.guard(ctx, dir, allowDirty); err != nil {
		return err
	}
	spec := render.SpecOf(st)
	spec.Detached = append(spec.Detached, name)
	res, err := render.Render(a.fsys, a.version, spec)
	if err != nil {
		return fmt.Errorf("штамп сервиса: %w", err)
	}
	// Меняется только штамп: флаг возможности и хеши её файлов платформы.
	for i := range st.Features {
		if st.Features[i].Name == name {
			st.Features[i].Detached = true
		}
	}
	for p := range st.PlatformFiles {
		if _, ok := res.Stamp.PlatformFiles[p]; !ok {
			if f, inTree := res.Tree.Get(p); inTree && f.Feature == name {
				delete(st.PlatformFiles, p)
			}
		}
	}
	if err := apply.Apply(dir, apply.Plan{Writes: map[string][]byte{stamp.File: st.Bytes()}}); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "Возможность %s отсоединена: add и upgrade её файлы больше не трогают.\n", name)
	return nil
}

func (a *app) cmdCheck(_ context.Context, args []string) error {
	var dir string
	pos, err := a.flags("check", args, func(f *flag.FlagSet) { f.StringVar(&dir, "dir", ".", "") })
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return usagef("у команды нет аргументов")
	}
	st, err := readStamp(dir)
	if err != nil {
		return err
	}
	paths := make([]string, 0, len(st.PlatformFiles))
	for p := range st.PlatformFiles {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	var problems []string
	// Список возможностей и набор файлов платформы сверяет генератор той же
	// версии: чужой версии шаблона он не знает.
	if st.Template == a.version {
		res, err := render.Render(a.fsys, a.version, render.SpecOf(st))
		if err != nil {
			return fmt.Errorf("%s расходится с шаблоном %s: %w", stamp.File, a.version, err)
		}
		for _, p := range res.Tree.Paths() {
			if _, want := res.Stamp.PlatformFiles[p]; !want {
				continue
			}
			if _, have := st.PlatformFiles[p]; !have {
				problems = append(problems, p+" — нет в "+stamp.File)
			}
		}
		for _, p := range paths {
			if _, want := res.Stamp.PlatformFiles[p]; !want {
				problems = append(problems, p+" — записан в "+stamp.File+", но в шаблоне такого файла платформы нет")
			}
		}
	}
	for _, p := range paths {
		if err := tree.CheckPath(p); err != nil {
			return fmt.Errorf("%s: %w", stamp.File, err)
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p))) //nolint:gosec // G304: путь из штампа, проверен CheckPath
		switch {
		case errors.Is(err, fs.ErrNotExist):
			problems = append(problems, p+" — удалён")
		case err != nil:
			return fmt.Errorf("прочитать %s: %w", p, err)
		case stamp.Hash(data) != st.PlatformFiles[p]:
			problems = append(problems, p+" — изменён")
		}
	}
	if len(problems) > 0 {
		fmt.Fprintln(a.stdout, "Файлы платформы расходятся со штампом:")
		for _, p := range problems {
			fmt.Fprintf(a.stdout, "  %s\n", p)
		}
		fmt.Fprintf(a.stdout, "Эти файлы перезаписывает генератор. Верните их (git checkout) или перенесите правки в свои файлы.\n")
		return errReported
	}
	fmt.Fprintf(a.stdout, "Файлы платформы не изменены: %d, шаблон %s.\n", len(paths), st.Template)
	return nil
}

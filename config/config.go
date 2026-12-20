package config

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/caarlos0/env/v11"
)

// Validator реализуют конфиги, которые умеют проверять себя.
type Validator interface {
	Validate() error
}

// Load читает переменные окружения в T и проверяет результат. Ошибки разбора
// возвращаются все сразу, а не по первой.
//
// Значения берутся из окружения процесса (или [WithEnvironment]), поверх
// которого накладываются наборы [WithValues].
//
// Ошибка разбора называет переменную, поле и тип, но не значение: оно может
// быть секретом. Исходная ошибка caarlos0/env в цепочку не входит.
//
// Проверка — та же, что у [Validate]. Ошибка Validate дополнительно
// помечается переменными окружения. Если в тексте ошибки есть Go-имена полей
// этой структуры (целым словом, вне кавычек; для вложенных — путь через
// точку), метка называет их переменные: "Service (env SERVICE_NAME): ...".
// Иначе, а также если таких полей больше трёх, метка — префикс переменных
// структуры ([WithPrefix] и цепочка envPrefix), если он есть:
// "Log (env APP_LOG_*): ...". Метка — подсказка человеку; тексты ошибок — не
// контракт.
func Load[T any](opts ...Option) (T, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	values := o.resolve()
	cfg, err := env.ParseAsWithOptions[T](env.Options{
		Prefix:      o.prefix,
		Environment: values,
	})
	if err != nil {
		return cfg, fmt.Errorf("config: %w", withVarNames[T](err, o.prefix, values))
	}
	w := walker{markEnv: true}
	if err := w.validate(reflect.ValueOf(&cfg).Elem(), "", o.prefix, false); err != nil {
		return cfg, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}

// Validate рекурсивно проверяет cfg, заполненную любым загрузчиком.
//
// Validate вызывается у каждой вложенной структуры (у значения или
// указателя), которая реализует [Validator], сначала глубже, и в конце у
// самой cfg. Обходятся экспортируемые поля-структуры и ненулевые указатели на
// структуры на любой глубине. Ошибки всех Validate объединяются. Поэтому
// корневому Validate не нужно вызывать вложенные: он проверяет только связи
// между полями.
//
// Ошибка вложенной структуры помечается её путём от корня через точку:
// "Server.Debug: ...". Встроенные (anonymous) поля в путь не входят.
// Если Validate вернул errors.Join, путь ставится у каждой ошибки.
//
// Встроенные структуры: если cfg или вложенная структура реализует
// Validator — своим методом или поднятым из встроенного поля, — Validate
// встроенного поля отдельно не вызывается (иначе поднятый метод сработал бы
// дважды). Собственный Validate внешней структуры сам вызывает Validate
// встроенной, если это нужно.
//
// Тексты ошибок — не контракт: проверяйте их через errors.Is и errors.As,
// ошибки Validate вложенных структур оборачиваются через %w. nil и тип, который
// не является структурой, — ошибка программиста без сторожевого значения.
func Validate[T any](cfg *T) error {
	if cfg == nil {
		return errors.New("config: nil config")
	}
	v := reflect.ValueOf(cfg).Elem()
	if v.Kind() != reflect.Struct {
		return fmt.Errorf("config: %s is not a struct", v.Type())
	}
	return (walker{}).validate(v, "", "", false)
}

// walker обходит конфиг. markEnv — пометка префикса переменных (для Load).
type walker struct {
	markEnv bool
}

// validate вызывает Validate у вложенных структур (сначала глубже), затем у v.
// v должно быть адресуемым, чтобы найти Validate с получателем-указателем.
// path — путь v от корня, prefix — накопленный префикс переменных v.
//
// Встроенные (anonymous) поля следуют семантике встраивания Go: если v
// реализует Validator — своим методом или поднятым из встроенного поля, —
// вызывается только Validate у v, а не ещё раз у встроенного поля. Иначе
// поднятый метод сработал бы дважды. Собственный Validate внешней структуры
// сам решает, вызывать ли Validate встроенной.
func (w walker) validate(v reflect.Value, path, prefix string, skipSelf bool) error {
	if v.Kind() != reflect.Struct {
		return nil
	}
	_, selfValidates := validator(v)
	var errs []error
	t := v.Type()
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		f := v.Field(i)
		if f.Kind() == reflect.Pointer {
			if f.IsNil() {
				continue
			}
			f = f.Elem()
		}
		fieldPath := path
		if !sf.Anonymous {
			fieldPath = joinPath(path, sf.Name)
		}
		errs = append(errs, w.validate(f, fieldPath, prefix+sf.Tag.Get("envPrefix"), sf.Anonymous && selfValidates))
	}
	if val, ok := validator(v); ok && !skipSelf {
		errs = append(errs, w.annotate(val.Validate(), path, prefix, t))
	}
	return errors.Join(errs...)
}

// annotate помечает ошибку Validate структуры t её путём и (для Load)
// переменными окружения. Ошибки из errors.Join помечаются по отдельности.
func (w walker) annotate(err error, path, prefix string, t reflect.Type) error {
	if err == nil {
		return nil
	}
	var vars map[string]string
	if w.markEnv {
		vars = fieldVars(t, prefix)
	}
	label := func(e error) string {
		if !w.markEnv {
			return path
		}
		if keys := mentioned(e.Error(), vars); len(keys) > 0 {
			return strings.TrimSpace(path + " (env " + strings.Join(keys, ", ") + ")")
		}
		if prefix != "" {
			return strings.TrimSpace(path + " (env " + prefix + "*)")
		}
		return path
	}
	wrap := func(e error) error {
		if l := label(e); l != "" {
			return fmt.Errorf("%s: %w", l, e)
		}
		return e
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok { //nolint:errorlint // нужен именно Join этого уровня
		inner := joined.Unwrap()
		out := make([]error, 0, len(inner))
		for _, e := range inner {
			out = append(out, wrap(e))
		}
		return errors.Join(out...)
	}
	return wrap(err)
}

// maxHintVars — больше упомянутых полей подсказка не называет: длинный список
// скорее означает ложные совпадения.
const maxHintVars = 3

var (
	// quoted — строки в кавычках: в них значения, а не имена полей.
	quoted = regexp.MustCompile("\"(?:[^\"\\\\]|\\\\.)*\"|`[^`]*`")
	// ident — слово-идентификатор или путь через точку.
	ident = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*`)
)

// mentioned возвращает переменные полей, Go-имена которых встречаются в
// тексте ошибки целым словом вне кавычек, в порядке появления. Больше
// maxHintVars — nil.
func mentioned(msg string, vars map[string]string) []string {
	if len(vars) == 0 {
		return nil
	}
	var keys []string
	for _, word := range ident.FindAllString(quoted.ReplaceAllString(msg, " "), -1) {
		if key, ok := vars[word]; ok && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	if len(keys) > maxHintVars {
		return nil
	}
	return keys
}

// fieldVars сопоставляет Go-путь поля структуры t (через точку, поля
// встроенных структур — поднятыми именами) с полным именем переменной,
// которая его заполняет. Поля без переменной в карту не входят.
func fieldVars(t reflect.Type, prefix string) map[string]string {
	vars := map[string]string{}
	var walk func(t reflect.Type, path, prefix string, seen []reflect.Type)
	walk = func(t reflect.Type, path, prefix string, seen []reflect.Type) {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || slices.Contains(seen, t) {
			return
		}
		seen = append(seen, t)
		for f := range t.Fields() {
			if !f.IsExported() {
				continue
			}
			fieldPath := joinPath(path, f.Name)
			if tag, ok := f.Tag.Lookup("env"); ok {
				if name, _, _ := strings.Cut(tag, ","); name != "" && name != "-" {
					if _, dup := vars[fieldPath]; !dup {
						vars[fieldPath] = prefix + name
					}
				}
				continue
			}
			if f.Anonymous {
				fieldPath = path
			}
			walk(f.Type, fieldPath, prefix+f.Tag.Get("envPrefix"), seen)
		}
	}
	walk(t, "", prefix, nil)
	return vars
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// validator находит Validate у значения или у указателя.
func validator(v reflect.Value) (Validator, bool) {
	if val, ok := reflect.TypeAssert[Validator](v); ok {
		return val, true
	}
	if v.CanAddr() {
		return reflect.TypeAssert[Validator](v.Addr())
	}
	return nil, false
}

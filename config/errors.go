package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"strings"

	"github.com/caarlos0/env/v11"
)

// candidate — переменная окружения, которая заполняет поле структуры.
type candidate struct {
	key    string              // полное имя переменной, с префиксами
	prefix string              // префикс, под которым разбирается поле
	field  reflect.StructField // поле с исходными тегами env
}

// withVarNames дополняет ошибки разбора именем переменной окружения (env
// сообщает только имя поля структуры, а оператору нужна переменная) и убирает
// из них значение переменной: оно может быть секретом. Исходные ошибки env со
// значением в цепочку не входят, чтобы значение не достали через errors.As.
// values — итоговый набор Load; nil — окружение процесса.
func withVarNames[T any](err error, prefix string, values map[string]string) error {
	var agg env.AggregateError
	if !errors.As(err, &agg) {
		return err
	}
	fields := fieldCandidates(reflect.TypeFor[T](), prefix)
	errs := make([]error, 0, len(agg.Errors))
	for _, e := range agg.Errors {
		errs = append(errs, masked(e, fields, values))
	}
	return errors.Join(errs...)
}

// masked заменяет ошибку env, текст которой содержит значение переменной,
// ошибкой без значения. Остальные ошибки возвращаются как есть.
func masked(e error, fields map[string][]candidate, values map[string]string) error {
	if pe, ok := errors.AsType[env.ParseError](e); ok {
		msg := fmt.Sprintf("parse error on field %q of type %q", pe.Name, pe.Type)
		if keys := guilty(fields[pe.Name], values); len(keys) > 0 {
			msg = strings.Join(keys, " | ") + ": " + msg
		}
		return errors.New(msg)
	}
	if fe, ok := errors.AsType[env.LoadFileContentError](e); ok {
		// Имя файла — значение переменной. Оставляем только вид ошибки.
		msg := fe.Key + ": could not load content of file named by the variable"
		for _, kind := range []error{fs.ErrNotExist, fs.ErrPermission} {
			if errors.Is(fe.Err, kind) {
				return fmt.Errorf("%s: %w", msg, kind)
			}
		}
		return errors.New(msg)
	}
	return e
}

// guilty возвращает переменные, значение которых не разбирается: одно имя поля
// во вложенных структурах может соответствовать нескольким переменным, а
// ошибка env называет только поле. Каждое значение разбирается заново тем же
// env с теми же тегами. Если виновника определить не удалось, возвращаются
// все кандидаты.
func guilty(cands []candidate, values map[string]string) []string {
	var bad, all []string
	for _, c := range cands {
		all = append(all, c.key)
		environment := map[string]string{}
		if val, ok := lookup(c.key, values); ok {
			environment[c.key] = val
		}
		probe := reflect.New(reflect.StructOf([]reflect.StructField{{
			Name: "V",
			Type: c.field.Type,
			Tag:  c.field.Tag,
		}}))
		err := env.ParseWithOptions(probe.Interface(), env.Options{Prefix: c.prefix, Environment: environment})
		if _, ok := errors.AsType[env.ParseError](err); ok {
			bad = append(bad, c.key)
		}
	}
	if len(bad) == 0 {
		return all
	}
	return bad
}

// lookup читает переменную из того же набора, что и Load: values или, если
// он nil, окружение процесса.
func lookup(key string, values map[string]string) (string, bool) {
	if values != nil {
		val, ok := values[key]
		return val, ok
	}
	return os.LookupEnv(key)
}

// fieldCandidates сопоставляет имя поля с переменными, которые его заполняют
// (с учётом envPrefix).
func fieldCandidates(t reflect.Type, prefix string) map[string][]candidate {
	fields := map[string][]candidate{}
	var walk func(t reflect.Type, prefix string)
	walk = func(t reflect.Type, prefix string) {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct {
			return
		}
		for f := range t.Fields() {
			if tag, ok := f.Tag.Lookup("env"); ok {
				if name, _, _ := strings.Cut(tag, ","); name != "" && name != "-" {
					fields[f.Name] = append(fields[f.Name], candidate{key: prefix + name, prefix: prefix, field: f})
				}
				continue
			}
			walk(f.Type, prefix+f.Tag.Get("envPrefix"))
		}
	}
	walk(t, prefix)
	return fields
}

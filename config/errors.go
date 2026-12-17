package config

import (
	"errors"
	"fmt"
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

// withVarNames дополняет ошибки разбора именем переменной окружения:
// env сообщает только имя поля структуры, а оператору нужна переменная.
func withVarNames[T any](err error, o options) error {
	var agg env.AggregateError
	if !errors.As(err, &agg) {
		return err
	}
	fields := fieldCandidates(reflect.TypeFor[T](), o.prefix)
	errs := make([]error, 0, len(agg.Errors))
	for _, e := range agg.Errors {
		if pe, ok := errors.AsType[env.ParseError](e); ok {
			if keys := guilty(fields[pe.Name], o); len(keys) > 0 {
				e = fmt.Errorf("%s: %w", strings.Join(keys, " | "), e)
			}
		}
		errs = append(errs, e)
	}
	return errors.Join(errs...)
}

// guilty возвращает переменные, значение которых не разбирается: одно имя поля
// во вложенных структурах может соответствовать нескольким переменным, а
// ошибка env называет только поле. Каждое значение разбирается заново тем же
// env с теми же тегами. Если виновника определить не удалось, возвращаются
// все кандидаты.
func guilty(cands []candidate, o options) []string {
	var bad, all []string
	for _, c := range cands {
		all = append(all, c.key)
		environment := map[string]string{}
		if val, ok := lookup(c.key, o); ok {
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

// lookup читает переменную из того же окружения, что и Load.
func lookup(key string, o options) (string, bool) {
	if o.environment != nil {
		val, ok := o.environment[key]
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

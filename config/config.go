package config

import (
	"errors"
	"fmt"
	"reflect"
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
// Проверка — та же, что у [Validate]. Ошибка вложенной структуры, у которой
// есть префикс переменных ([WithPrefix] и цепочка envPrefix), дополнительно
// помечается им: "Log (env APP_LOG_*): ...". Тексты ошибок — не контракт.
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
		errs = append(errs, w.annotate(val.Validate(), path, prefix))
	}
	return errors.Join(errs...)
}

// annotate помечает ошибку Validate структуры её путём и (для Load)
// префиксом переменных. Ошибки из errors.Join помечаются по отдельности.
func (w walker) annotate(err error, path, prefix string) error {
	if err == nil {
		return nil
	}
	label := path
	if w.markEnv && prefix != "" {
		label = strings.TrimSpace(label + " (env " + prefix + "*)")
	}
	if label == "" {
		return err
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok { //nolint:errorlint // нужен именно Join этого уровня
		inner := joined.Unwrap()
		out := make([]error, 0, len(inner))
		for _, e := range inner {
			out = append(out, fmt.Errorf("%s: %w", label, e))
		}
		return errors.Join(out...)
	}
	return fmt.Errorf("%s: %w", label, err)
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

package config

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/caarlos0/env/v11"
)

// Validator реализуют конфиги, которые умеют проверять себя.
type Validator interface {
	Validate() error
}

// Load читает переменные окружения в T и проверяет результат. Ошибки разбора
// возвращаются все сразу, а не по первой.
//
// Validate вызывается у каждой вложенной структуры T, которая реализует
// [Validator] (у значения или указателя), и в конце у самой T. Обходятся
// экспортируемые поля-структуры и ненулевые указатели на структуры на любой
// глубине. Ошибки всех Validate объединяются. Поэтому корневому Validate не
// нужно вызывать вложенные: он проверяет только связи между полями.
//
// Встроенные (anonymous) структуры: если T или вложенная структура реализует
// Validator — своим методом или поднятым из встроенного поля, — Validate
// встроенного поля отдельно не вызывается (иначе поднятый метод сработал бы
// дважды). Собственный Validate внешней структуры сам вызывает Validate
// встроенной, если это нужно.
func Load[T any](opts ...Option) (T, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	cfg, err := env.ParseAsWithOptions[T](env.Options{
		Prefix:      o.prefix,
		Environment: o.environment,
	})
	if err != nil {
		return cfg, fmt.Errorf("config: %w", withVarNames[T](err, o))
	}
	if err := validate(reflect.ValueOf(&cfg).Elem(), false); err != nil {
		return cfg, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}

// validate вызывает Validate у вложенных структур (сначала глубже), затем у v.
// v должно быть адресуемым, чтобы найти Validate с получателем-указателем.
//
// Встроенные (anonymous) поля следуют семантике встраивания Go: если v
// реализует Validator — своим методом или поднятым из встроенного поля, —
// вызывается только Validate у v, а не ещё раз у встроенного поля. Иначе
// поднятый метод сработал бы дважды. Собственный Validate внешней структуры
// сам решает, вызывать ли Validate встроенной.
func validate(v reflect.Value, skipSelf bool) error {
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
		errs = append(errs, validate(f, sf.Anonymous && selfValidates))
	}
	if val, ok := validator(v); ok && !skipSelf {
		errs = append(errs, val.Validate())
	}
	return errors.Join(errs...)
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

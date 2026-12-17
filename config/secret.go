package config

import "log/slog"

const mask = "***"

// Secret — строка, которая не утекает в логи и вывод: String, GoString,
// LogValue, MarshalJSON и MarshalText возвращают "***". Настоящее значение
// доступно только через Value.
//
// Значение хранится за указателем. Поэтому даже в неэкспортируемом поле
// структуры, где fmt не вызывает методы, печатается адрес, а не секрет.
//
// Из переменной окружения Secret читается через UnmarshalText. В коде он
// создаётся через [NewSecret]. Нулевое значение — пустой секрет. Сравнивайте
// секреты через Value: == сравнивает указатели.
//
// Защита работает, пока вывод идёт через методы или fmt. Дамперы, которые
// обходят структуру рефлексией с выключенными методами и разыменовывают
// указатели (например, go-spew с DisableMethods, на котором печатают diff
// некоторые библиотеки assert), выведут значение. Не передавайте конфиг
// с секретами в такие дамперы, в том числе в сравнения в тестах.
type Secret struct {
	v *string
}

// NewSecret оборачивает строку в Secret.
func NewSecret(s string) Secret { return Secret{v: &s} }

// Value возвращает настоящее значение секрета.
func (s Secret) Value() string {
	if s.v == nil {
		return ""
	}
	return *s.v
}

// String возвращает маску.
func (Secret) String() string { return mask }

// GoString возвращает маску для %#v.
func (Secret) GoString() string { return mask }

// LogValue возвращает маску для slog.
func (Secret) LogValue() slog.Value { return slog.StringValue(mask) }

// MarshalJSON возвращает маску в JSON.
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + mask + `"`), nil }

// MarshalText возвращает маску для текстовых кодировщиков. Обратное
// преобразование через UnmarshalText поэтому не восстанавливает значение.
func (Secret) MarshalText() ([]byte, error) { return []byte(mask), nil }

// UnmarshalText сохраняет значение секрета. Его вызывает [Load] при чтении
// переменной окружения.
func (s *Secret) UnmarshalText(b []byte) error {
	*s = NewSecret(string(b))
	return nil
}

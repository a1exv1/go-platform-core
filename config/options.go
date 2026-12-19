package config

import (
	"maps"
	"os"
	"strings"
)

// Option настраивает Load.
type Option func(*options)

type options struct {
	prefix      string
	environment map[string]string
	values      []map[string]string
}

// WithPrefix добавляет префикс ко всем именам переменных.
func WithPrefix(prefix string) Option {
	return func(o *options) { o.prefix = prefix }
}

// WithEnvironment задаёт нижний слой значений вместо окружения процесса.
// Нужна в основном в тестах. Наборы [WithValues] накладываются поверх неё
// независимо от порядка опций.
func WithEnvironment(env map[string]string) Option {
	return func(o *options) { o.environment = env }
}

// WithValues накладывает набор «имя переменной → значение» поверх окружения
// процесса (или карты [WithEnvironment]). Ключи — полные имена переменных,
// как в окружении: с префиксом [WithPrefix] и цепочкой envPrefix. Ключ с
// пустым значением считается заданным, как NAME="" в окружении.
//
// Несколько WithValues накапливаются: более поздний набор перекрывает более
// ранний. Карта копируется при вызове WithValues, Load её не изменяет.
// Ключи, которых нет в конфиге, Load не читает.
//
// Набор собирает код сервиса до вызова Load: например, [ReadDir] или клиент
// хранилища секретов.
func WithValues(values map[string]string) Option {
	layer := maps.Clone(values)
	return func(o *options) { o.values = append(o.values, layer) }
}

// resolve собирает итоговый набор значений: нижний слой — карта
// WithEnvironment или окружение процесса, сверху наборы WithValues по
// порядку. nil — читать окружение процесса как есть (без опций).
func (o options) resolve() map[string]string {
	if len(o.values) == 0 {
		return o.environment
	}
	out := maps.Clone(o.environment)
	if o.environment == nil {
		out = environ()
	}
	for _, layer := range o.values {
		maps.Copy(out, layer)
	}
	return out
}

// environ читает окружение процесса в карту.
func environ() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			out[k] = v
		}
	}
	return out
}

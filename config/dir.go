package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// maxFileSize — наибольший размер файла в [ReadDir].
const maxFileSize = 1 << 20

var errTooLarge = fmt.Errorf("larger than %d bytes", maxFileSize)

// ReadDir читает каталог в набор значений для [WithValues]: имя файла — имя
// переменной, содержимое — значение. Так читается том секрета Kubernetes,
// каталог CSI или агента хранилища секретов.
//
// Имена не проверяются и не преобразуются: ключи, которых нет в конфиге, Load
// не читает. Берутся обычные файлы и символические ссылки на них.
// Подкаталоги, ссылки на каталоги, прочие записи и записи с именем на "."
// пропускаются: в томе Kubernetes это ..data и каталог с отметкой времени.
//
// В конце значения отбрасывается ровно один перевод строки ("\n" или
// "\r\n"), остальное содержимое не меняется: из "v\n\n" получается "v\n".
//
// Ошибка — каталога нет или он не читается, битая ссылка, файл не читается или
// больше 1 МиБ; она называет файл, но не содержит его содержимого. Пустой
// каталог — пустой набор без ошибки.
func ReadDir(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("config: read dir: %w", err)
	}
	values := make(map[string]string, len(entries))
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		val, ok, err := readValue(dir, name)
		if err != nil {
			return nil, err
		}
		if ok {
			values[name] = val
		}
	}
	return values, nil
}

// readValue читает значение из обычного файла (ссылка разыменовывается).
// ok = false — запись не обычный файл и пропускается.
func readValue(dir, name string) (val string, ok bool, err error) {
	fail := func(err error) (string, bool, error) {
		return "", false, fmt.Errorf("config: read dir: file %q: %w", name, err)
	}
	path := filepath.Join(dir, name)
	info, err := os.Stat(path)
	if err != nil {
		return fail(err)
	}
	if !info.Mode().IsRegular() {
		return "", false, nil
	}
	if info.Size() > maxFileSize {
		return fail(errTooLarge)
	}
	f, err := os.Open(path) //nolint:gosec // путь задаёт код сервиса
	if err != nil {
		return fail(err)
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return fail(err)
	}
	if len(b) > maxFileSize {
		return fail(errTooLarge)
	}
	s := string(b)
	if t, found := strings.CutSuffix(s, "\r\n"); found {
		return t, true, nil
	}
	s, _ = strings.CutSuffix(s, "\n")
	return s, true, nil
}

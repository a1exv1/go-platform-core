// Package buildinfo описывает сборку и окружение сервиса: имя, версию,
// коммит и среду развёртывания.
//
// Версия и коммит задаются при сборке через ldflags:
//
//	go build -ldflags "-X github.com/a1exv1/go-platform-core/buildinfo.version=v1.2.3 \
//	    -X github.com/a1exv1/go-platform-core/buildinfo.commit=$(git rev-parse HEAD)"
//
// Если ldflags не заданы, значения берутся из [debug.ReadBuildInfo]: версия
// main-модуля (Go 1.24+ вычисляет её по git-тегу, с суффиксом +dirty для
// рабочей копии с изменениями) и vcs.revision (с суффиксом -dirty при
// vcs.modified=true). Если и там пусто — "dev" и "unknown". go run и
// go build -buildvcs=false сведений о VCS не записывают.
//
// Версия и коммит выбираются независимо: можно передать через ldflags только
// версию, а коммит возьмётся из vcs.revision. Значение из ldflags
// используется как есть, без суффикса -dirty.
//
// В Docker-сборке каталог .git обычно исключён, и vcs.revision недоступна,
// поэтому Dockerfile сервиса обязан передавать ldflags.
package buildinfo

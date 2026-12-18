package buildinfo

import "runtime/debug"

// Задаются при сборке через -ldflags "-X ...". См. документацию пакета.
var (
	version string
	commit  string
)

const (
	devVersion    = "dev"
	unknownCommit = "unknown"
	dirtySuffix   = "-dirty"
)

// Info — сведения о сервисе для логов и телеметрии.
type Info struct {
	Name        string
	Version     string
	Commit      string
	Environment string
}

// New собирает Info из конфига и данных сборки. Пустая Environment
// становится "local".
func New(cfg Config) Info {
	bi, ok := debug.ReadBuildInfo()
	v, c := resolve(version, commit, bi, ok)
	env := cfg.Environment
	if env == "" {
		env = defaultEnvironment
	}
	return Info{Name: cfg.Name, Version: v, Commit: c, Environment: env}
}

func resolve(ldVersion, ldCommit string, bi *debug.BuildInfo, ok bool) (v, c string) {
	v, c = ldVersion, ldCommit
	if ok && bi != nil {
		if v == "" && bi.Main.Version != "(devel)" {
			v = bi.Main.Version
		}
		if c == "" {
			c = vcsCommit(bi.Settings)
		}
	}
	if v == "" {
		v = devVersion
	}
	if c == "" {
		c = unknownCommit
	}
	return v, c
}

// vcsCommit возвращает vcs.revision, а для сборки из рабочей копии
// с незакоммиченными изменениями (vcs.modified=true) — с суффиксом -dirty.
func vcsCommit(settings []debug.BuildSetting) string {
	var rev string
	var modified bool
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if rev != "" && modified {
		return rev + dirtySuffix
	}
	return rev
}

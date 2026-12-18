package buildinfo

import (
	"runtime/debug"
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	t.Parallel()
	withRev := &debug.BuildInfo{
		Main:     debug.Module{Version: "v1.2.3"},
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}},
	}
	dirty := &debug.BuildInfo{
		Main:     debug.Module{Version: "v1.2.3+dirty"},
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}, {Key: "vcs.modified", Value: "true"}},
	}
	clean := &debug.BuildInfo{
		Main:     debug.Module{Version: "v1.2.3"},
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}, {Key: "vcs.modified", Value: "false"}},
	}
	tests := []struct {
		name                 string
		ldVersion, ldCommit  string
		bi                   *debug.BuildInfo
		ok                   bool
		wantVersion, wantCmt string
	}{
		{"ldflags win", "v9.9.9", "fff", withRev, true, "v9.9.9", "fff"},
		{"from build info", "", "", withRev, true, "v1.2.3", "abc"},
		{"devel version", "", "", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true, "dev", "unknown"},
		{"no build info", "", "", nil, false, "dev", "unknown"},
		{"no revision", "", "", &debug.BuildInfo{Main: debug.Module{Version: "v1.0.0"}}, true, "v1.0.0", "unknown"},
		{"dirty tree", "", "", dirty, true, "v1.2.3+dirty", "abc-dirty"},
		{"clean tree", "", "", clean, true, "v1.2.3", "abc"},
		{"ldflags commit not marked", "", "fff", dirty, true, "v1.2.3+dirty", "fff"},
		{"ldflags version, commit from vcs", "v9.9.9", "", dirty, true, "v9.9.9", "abc-dirty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			v, c := resolve(tt.ldVersion, tt.ldCommit, tt.bi, tt.ok)
			if v != tt.wantVersion || c != tt.wantCmt {
				t.Errorf("resolve() = %q, %q; want %q, %q", v, c, tt.wantVersion, tt.wantCmt)
			}
		})
	}
}

func TestConfigValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		cfg     Config
		wantErr string
	}{
		{"ok", Config{Name: "svc", Environment: "prod"}, ""},
		{"no name", Config{Environment: "prod"}, "Name is required"},
		{"zero env is default", Config{Name: "svc"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.cfg.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Validate() = %v, want error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestNewDefaultEnvironment(t *testing.T) {
	t.Parallel()
	if got := New(Config{Name: "svc"}).Environment; got != "local" {
		t.Errorf("New().Environment = %q, want local", got)
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	info := New(Config{Name: "svc", Environment: "prod"})
	if info.Name != "svc" || info.Environment != "prod" {
		t.Errorf("New() = %+v", info)
	}
	if info.Version == "" || info.Commit == "" {
		t.Errorf("New() version/commit empty: %+v", info)
	}
}

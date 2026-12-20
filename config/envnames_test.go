package config_test

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/a1exv1/go-platform-core/buildinfo"
	"github.com/a1exv1/go-platform-core/config"
	"github.com/a1exv1/go-platform-core/logx"
)

// loadErr возвращает текст ошибки Load[T] на окружении env.
func loadErr[T any](t *testing.T, env map[string]string, opts ...config.Option) string {
	t.Helper()
	_, err := config.Load[T](append([]config.Option{config.WithEnvironment(env)}, opts...)...)
	if err == nil {
		t.Fatal("Load() error = nil")
	}
	return err.Error()
}

func TestLoadValidateNamesVariable(t *testing.T) {
	t.Parallel()
	type root struct {
		Service buildinfo.Config
	}
	got := loadErr[root](t, map[string]string{})
	if want := "config: Service (env SERVICE_NAME): buildinfo: Name is required"; got != want {
		t.Errorf("Load() = %q, want %q", got, want)
	}
}

func TestLoadValidateNamesVariableWithPrefixes(t *testing.T) {
	t.Parallel()
	type group struct {
		Service *buildinfo.Config
	}
	type root struct {
		Sub group `envPrefix:"X_"`
	}
	cfg := map[string]string{}
	_, err := config.Load[root](config.WithEnvironment(cfg))
	if err != nil {
		t.Fatalf("nil pointer must not be validated: %v", err)
	}
	type rootValue struct {
		Sub struct{ Service buildinfo.Config } `envPrefix:"X_"`
	}
	got := loadErr[rootValue](t, cfg, config.WithPrefix("APP_"))
	if want := "config: Sub.Service (env APP_X_SERVICE_NAME): buildinfo: Name is required"; got != want {
		t.Errorf("Load() = %q, want %q", got, want)
	}
}

type poolConfig struct {
	Mode string `env:"MODE"`
	Max  int    `env:"MAX"`
	Min  int    `env:"MIN"`
}

func (c poolConfig) Validate() error {
	var errs []error
	if c.Mode != "" {
		errs = append(errs, fmt.Errorf("pool: Mode %q is unknown", c.Mode))
	}
	if c.Max < c.Min {
		errs = append(errs, fmt.Errorf("pool: Max (%d) must not be less than Min (%d)", c.Max, c.Min))
	}
	return errors.Join(errs...)
}

func TestLoadValidateNamesEveryMentionedVariable(t *testing.T) {
	t.Parallel()
	type root struct {
		DB poolConfig `envPrefix:"PG_"`
	}
	// Значение в кавычках ("Max") — не имя поля.
	got := loadErr[root](t, map[string]string{"PG_MODE": "Max", "PG_MAX": "1", "PG_MIN": "2"})
	want := "config: DB (env PG_MODE): pool: Mode \"Max\" is unknown\n" +
		"DB (env PG_MAX, PG_MIN): pool: Max (1) must not be less than Min (2)"
	if got != want {
		t.Errorf("Load() = %q, want %q", got, want)
	}
}

type corsPart struct {
	Origins []string `env:"ORIGINS"`
}

type serverConfig struct {
	Addr string   `env:"ADDR"`
	CORS corsPart `envPrefix:"CORS_"`
}

func (c serverConfig) Validate() error {
	if len(c.CORS.Origins) > 0 && c.Addr == "" {
		return errors.New("server: CORS.Origins requires Addr")
	}
	return nil
}

func TestLoadValidateNamesNestedField(t *testing.T) {
	t.Parallel()
	type root struct {
		HTTP serverConfig `envPrefix:"HTTP_"`
	}
	got := loadErr[root](t, map[string]string{"HTTP_CORS_ORIGINS": "*"})
	if want := "config: HTTP (env HTTP_CORS_ORIGINS, HTTP_ADDR): server: CORS.Origins requires Addr"; got != want {
		t.Errorf("Load() = %q, want %q", got, want)
	}
}

type promotedName struct {
	EmbeddedPart
}

func (p promotedName) Validate() error {
	if p.Name == "" {
		return errors.New("Name is required")
	}
	return nil
}

func TestLoadValidateNamesPromotedField(t *testing.T) {
	t.Parallel()
	got := loadErr[promotedName](t, map[string]string{}, config.WithPrefix("APP_"))
	if want := "config: (env APP_NAME): Name is required"; got != want {
		t.Errorf("Load() = %q, want %q", got, want)
	}
}

func TestLoadValidateWithoutFieldKeepsPrefixMark(t *testing.T) {
	t.Parallel()
	type root struct {
		Log loadLeaf `envPrefix:"LOG_"`
	}
	// "Format" в тексте нет: метка — префикс структуры.
	got := loadErr[root](t, map[string]string{"LOG_FORMAT": "xml"})
	if want := "config: Log (env LOG_*): bad format"; got != want {
		t.Errorf("Load() = %q, want %q", got, want)
	}
}

// Fixture — Validate возвращает текст из FIXTURE_ERR: строки — отдельные
// ошибки errors.Join, как у настоящих конфигов. Встраивается в копии
// конфигов библиотек, Validate поднимается во внешнюю структуру.
type Fixture struct {
	FixtureErr string `env:"FIXTURE_ERR"`
}

func (f Fixture) Validate() error {
	if f.FixtureErr == "" {
		return nil
	}
	var errs []error
	for _, line := range strings.Split(f.FixtureErr, "\n") {
		errs = append(errs, errors.New(line))
	}
	return errors.Join(errs...)
}

// Копии полей и тегов конфигов otelx v0.3.0, httpserver v0.1.1, pg v0.1.1:
// модули ядро не импортирует.
type otelReplica struct {
	Fixture
	Disabled        bool   `env:"OTEL_SDK_DISABLED"`
	TracesExporter  string `env:"OTEL_TRACES_EXPORTER"`
	MetricsExporter string `env:"OTEL_METRICS_EXPORTER"`
	Protocol        string `env:"OTEL_EXPORTER_OTLP_PROTOCOL"`
	TracesProtocol  string `env:"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL"`
	MetricsProtocol string `env:"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL"`
}

type corsReplica struct {
	AllowedOrigins   []string `env:"ALLOWED_ORIGINS"`
	AllowedMethods   []string `env:"ALLOWED_METHODS"`
	AllowedHeaders   []string `env:"ALLOWED_HEADERS"`
	ExposedHeaders   []string `env:"EXPOSED_HEADERS"`
	AllowCredentials bool     `env:"ALLOW_CREDENTIALS"`
}

type httpReplica struct {
	Fixture
	Addr                string        `env:"ADDR"`
	ReadHeaderTimeout   time.Duration `env:"READ_HEADER_TIMEOUT"`
	ReadTimeout         time.Duration `env:"READ_TIMEOUT"`
	WriteTimeout        time.Duration `env:"WRITE_TIMEOUT"`
	IdleTimeout         time.Duration `env:"IDLE_TIMEOUT"`
	MaxHeaderBytes      int           `env:"MAX_HEADER_BYTES"`
	IgnoreRemoteContext bool          `env:"IGNORE_REMOTE_CONTEXT"`
	CORS                corsReplica   `envPrefix:"CORS_"`
}

type pgReplica struct {
	Fixture
	Host                  string        `env:"HOST"`
	Port                  uint16        `env:"PORT"`
	Database              string        `env:"DATABASE"`
	User                  string        `env:"USER"`
	Password              config.Secret `env:"PASSWORD"`
	SSLMode               string        `env:"SSL_MODE"`
	SSLRootCert           string        `env:"SSL_ROOT_CERT"`
	ApplicationName       string        `env:"APPLICATION_NAME"`
	SearchPath            string        `env:"SEARCH_PATH"`
	ConnectTimeout        time.Duration `env:"CONNECT_TIMEOUT"`
	StatementTimeout      time.Duration `env:"STATEMENT_TIMEOUT"`
	MaxConns              int32         `env:"MAX_CONNS"`
	MinConns              int32         `env:"MIN_CONNS"`
	MinIdleConns          int32         `env:"MIN_IDLE_CONNS"`
	MaxConnLifetime       time.Duration `env:"MAX_CONN_LIFETIME"`
	MaxConnLifetimeJitter time.Duration `env:"MAX_CONN_LIFETIME_JITTER"`
	MaxConnIdleTime       time.Duration `env:"MAX_CONN_IDLE_TIME"`
	HealthCheckPeriod     time.Duration `env:"HEALTH_CHECK_PERIOD"`
	SlowQueryThreshold    time.Duration `env:"SLOW_QUERY_THRESHOLD"`
}

// serviceReplica — конфиг сервиса, как в шаблоне.
type serviceReplica struct {
	Service buildinfo.Config
	Log     logx.Config
	OTel    otelReplica
	HTTP    httpReplica `envPrefix:"HTTP_"`
	DB      pgReplica   `envPrefix:"PG_"`
}

// Тексты Validate — дословно из выпусков библиотек.
func TestLoadValidateLibraryMessages(t *testing.T) {
	t.Parallel()
	base := map[string]string{"SERVICE_NAME": "svc", "PG_DATABASE": "app"}
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			"buildinfo",
			map[string]string{"SERVICE_NAME": ""},
			"Service (env SERVICE_NAME): buildinfo: Name is required",
		},
		{
			"logx",
			map[string]string{"LOG_FORMAT": "xml"},
			`Log (env LOG_FORMAT): logx: Format "xml": want json or text`,
		},
		{
			"otelx traces exporter",
			map[string]string{"FIXTURE_ERR": `otelx: TracesExporter "jaeger": want otlp or none`},
			`OTel (env OTEL_TRACES_EXPORTER): otelx: TracesExporter "jaeger": want otlp or none`,
		},
		{
			"otelx metrics exporter",
			map[string]string{"FIXTURE_ERR": `otelx: MetricsExporter "x": want prometheus, otlp or none`},
			`OTel (env OTEL_METRICS_EXPORTER): otelx: MetricsExporter "x": want prometheus, otlp or none`,
		},
		{
			"otelx grpc",
			map[string]string{"FIXTURE_ERR": "otelx: OTLP over gRPC is not supported, use http/protobuf (TracesProtocol=grpc)"},
			"OTel (env OTEL_EXPORTER_OTLP_TRACES_PROTOCOL): otelx: OTLP over gRPC is not supported, use http/protobuf (TracesProtocol=grpc)",
		},
		{
			"otelx protocol",
			map[string]string{"FIXTURE_ERR": `otelx: Protocol "http/json" is not supported, use http/protobuf`},
			`OTel (env OTEL_EXPORTER_OTLP_PROTOCOL): otelx: Protocol "http/json" is not supported, use http/protobuf`,
		},
		{
			"httpserver negative",
			map[string]string{"HTTP_FIXTURE_ERR": "httpserver: ReadHeaderTimeout must not be negative\nhttpserver: MaxHeaderBytes must not be negative"},
			"HTTP (env HTTP_READ_HEADER_TIMEOUT): httpserver: ReadHeaderTimeout must not be negative\n" +
				"HTTP (env HTTP_MAX_HEADER_BYTES): httpserver: MaxHeaderBytes must not be negative",
		},
		{
			"httpserver origin",
			map[string]string{"HTTP_FIXTURE_ERR": `httpserver: CORS.AllowedOrigins: "ftp://x" is not scheme://host[:port] or *`},
			`HTTP (env HTTP_CORS_ALLOWED_ORIGINS): httpserver: CORS.AllowedOrigins: "ftp://x" is not scheme://host[:port] or *`,
		},
		{
			"httpserver credentials",
			map[string]string{"HTTP_FIXTURE_ERR": `httpserver: CORS.AllowCredentials must not be combined with CORS.AllowedOrigins "*"`},
			`HTTP (env HTTP_CORS_ALLOW_CREDENTIALS, HTTP_CORS_ALLOWED_ORIGINS): httpserver: CORS.AllowCredentials must not be combined with CORS.AllowedOrigins "*"`,
		},
		{
			"httpserver token",
			map[string]string{"HTTP_FIXTURE_ERR": `httpserver: CORS.AllowedMethods: "GET POST" is not a valid HTTP token`},
			`HTTP (env HTTP_CORS_ALLOWED_METHODS): httpserver: CORS.AllowedMethods: "GET POST" is not a valid HTTP token`,
		},
		{
			"pg database",
			map[string]string{"PG_DATABASE": "", "PG_FIXTURE_ERR": "pg: Database is required"},
			"DB (env PG_DATABASE): pg: Database is required",
		},
		{
			"pg ssl mode",
			map[string]string{"PG_FIXTURE_ERR": `pg: SSLMode "on" is not one of disable, allow, prefer, require, verify-ca, verify-full`},
			`DB (env PG_SSL_MODE): pg: SSLMode "on" is not one of disable, allow, prefer, require, verify-ca, verify-full`,
		},
		{
			"pg negative",
			map[string]string{"PG_FIXTURE_ERR": "pg: ConnectTimeout must not be negative"},
			"DB (env PG_CONNECT_TIMEOUT): pg: ConnectTimeout must not be negative",
		},
		{
			"pg conns",
			map[string]string{"PG_FIXTURE_ERR": "pg: MaxConns (1) must not be less than MinConns (2)"},
			"DB (env PG_MAX_CONNS, PG_MIN_CONNS): pg: MaxConns (1) must not be less than MinConns (2)",
		},
		{
			"pg jitter",
			map[string]string{"PG_FIXTURE_ERR": "pg: MaxConnLifetimeJitter (1m0s) must be less than MaxConnLifetime (30m0s)"},
			"DB (env PG_MAX_CONN_LIFETIME_JITTER, PG_MAX_CONN_LIFETIME): pg: MaxConnLifetimeJitter (1m0s) must be less than MaxConnLifetime (30m0s)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := maps.Clone(base)
			maps.Copy(env, tt.env)
			if got := loadErr[serviceReplica](t, env); got != "config: "+tt.want {
				t.Errorf("Load() =\n%q\nwant\n%q", got, "config: "+tt.want)
			}
		})
	}
}

func TestLoadValidateHintNegative(t *testing.T) {
	t.Parallel()
	type portPart struct {
		Port int `env:"PORT"`
	}
	type root struct {
		A Fixture
		B portPart  `envPrefix:"B_"`
		C pgReplica `envPrefix:"PG_"`
		D struct {
			Fixture
			Extra int
			Inner struct {
				Name string `env:"NAME"`
			}
		} `envPrefix:"D_"`
	}
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		// Port — поле чужой структуры B, а не A.
		{"foreign field", map[string]string{"FIXTURE_ERR": "Port is busy"}, "A: Port is busy"},
		{"quoted name", map[string]string{"PG_FIXTURE_ERR": `pg: value "Database" is reserved`}, `C (env PG_*): pg: value "Database" is reserved`},
		{"backquoted name", map[string]string{"PG_FIXTURE_ERR": "pg: value `Database` is reserved"}, "C (env PG_*): pg: value `Database` is reserved"},
		{"case and part of word", map[string]string{"PG_FIXTURE_ERR": "pg: database Hosts are Ports"}, "C (env PG_*): pg: database Hosts are Ports"},
		{"more than three", map[string]string{"PG_FIXTURE_ERR": "pg: Host, Port, User and Database conflict"}, "C (env PG_*): pg: Host, Port, User and Database conflict"},
		{"three", map[string]string{"PG_FIXTURE_ERR": "pg: Host, Port and User conflict"}, "C (env PG_HOST, PG_PORT, PG_USER): pg: Host, Port and User conflict"},
		{"field without variable", map[string]string{"D_FIXTURE_ERR": "Extra and Inner are bad"}, "D (env D_*): Extra and Inner are bad"},
		{"two levels", map[string]string{"D_FIXTURE_ERR": "Inner.Name is bad"}, "D (env D_NAME): Inner.Name is bad"},
		{"dotted unknown", map[string]string{"D_FIXTURE_ERR": "Inner.Port is bad"}, "D (env D_*): Inner.Port is bad"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := map[string]string{"PG_DATABASE": "app"}
			maps.Copy(env, tt.env)
			if got := loadErr[root](t, env); got != "config: "+tt.want {
				t.Errorf("Load() =\n%q\nwant\n%q", got, "config: "+tt.want)
			}
		})
	}
}

func TestLoadValidateTwoLevelPath(t *testing.T) {
	t.Parallel()
	type root struct {
		Fixture
		HTTP serverConfig `envPrefix:"HTTP_"`
	}
	got := loadErr[root](t, map[string]string{"APP_FIXTURE_ERR": "HTTP.CORS.Origins conflicts"}, config.WithPrefix("APP_"))
	if want := "config: (env APP_HTTP_CORS_ORIGINS): HTTP.CORS.Origins conflicts"; got != want {
		t.Errorf("Load() = %q, want %q", got, want)
	}
}

var errSentinel = errors.New("pool: Max is too high")

type sentinelConfig struct {
	Max int `env:"MAX"`
}

func (c sentinelConfig) Validate() error {
	if c.Max > 10 {
		return fmt.Errorf("wrapped: %w", errSentinel)
	}
	return nil
}

func TestLoadValidateHintKeepsChain(t *testing.T) {
	t.Parallel()
	type root struct {
		Pool sentinelConfig `envPrefix:"POOL_"`
	}
	_, err := config.Load[root](config.WithEnvironment(map[string]string{"POOL_MAX": "11"}))
	if !errors.Is(err, errSentinel) {
		t.Fatalf("errors.Is(errSentinel) = false: %v", err)
	}
	if want := "config: Pool (env POOL_MAX): wrapped: pool: Max is too high"; err.Error() != want {
		t.Errorf("Load() = %q, want %q", err, want)
	}
}

func TestLoadValidateHintHidesSecret(t *testing.T) {
	t.Parallel()
	type root struct {
		DB pgReplica `envPrefix:"PG_"`
	}
	got := loadErr[root](t, map[string]string{
		"PG_DATABASE": "app", "PG_PASSWORD": "hunter2", "PG_FIXTURE_ERR": "pg: Password is too short",
	})
	if want := "config: DB (env PG_PASSWORD): pg: Password is too short"; got != want {
		t.Errorf("Load() = %q, want %q", got, want)
	}
}

func TestValidateHasNoHint(t *testing.T) {
	t.Parallel()
	cfg := serviceReplica{DB: pgReplica{Database: "app"}}
	err := config.Validate(&cfg)
	if err == nil || err.Error() != "Service: buildinfo: Name is required" {
		t.Errorf("Validate() = %q", err)
	}
}

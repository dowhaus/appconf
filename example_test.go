package appconf_test

import (
	"fmt"
	"time"

	"github.com/dowhaus/appconf"
)

func ExampleConfig_precedence() {
	env := map[string]string{
		"MYAPP_PORT": "9000",
	}
	cfg := appconf.New(
		appconf.WithEnvPrefix("MYAPP"),
		appconf.WithEnvLookup(func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		}),
	)

	cfg.SetDefault("env", "dev")
	cfg.SetDefault("port", 8080)
	_ = cfg.ParseYAML([]byte("env: staging\ntimeout: 30s\n"))
	cfg.SetFlag("env", "prod")

	fmt.Println("env:", cfg.GetString("env"), "from:", cfg.SourceOf("env"))
	fmt.Println("port:", cfg.GetInt("port"), "from:", cfg.SourceOf("port"))
	fmt.Println("timeout:", cfg.GetDuration("timeout") == 30*time.Second)
	// Output:
	// env: prod from: flag
	// port: 9000 from: env
	// timeout: true
}

func ExampleConfig_Unmarshal() {
	type ServerConfig struct {
		Host    string        `yaml:"host"`
		Port    int           `yaml:"port"`
		Timeout time.Duration `yaml:"timeout"`
	}

	cfg, _ := appconf.ParseYAML([]byte("server:\n  host: 127.0.0.1\n  port: 8080\n  timeout: 5s\n"))
	cfg.SetFlag("server.port", 9090)

	var srv ServerConfig
	_ = cfg.UnmarshalKey("server", &srv)
	fmt.Printf("%s:%d (%s)\n", srv.Host, srv.Port, srv.Timeout)
	// Output:
	// 127.0.0.1:9090 (5s)
}

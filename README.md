# appconf

Pluggable, layered configuration library for Go supporting CLI flags, config files (JSON, YAML, TOML, `.env`), environment variables, and defaults.

## Highlights

- **Layered precedence**: Resolves keys across `SourceFlag` > `SourceFile` > `SourceEnv` > `SourceDotEnv` > `SourceDefault`, customizable via `WithPrecedence`.
- **Multiple file formats**: Loads JSON, YAML, TOML, and `.env` files (with automatic extension detection via `LoadFile`), flattening nested maps into dot-separated keys.
- **Flexible key normalization**: Matches `log-level`, `log.level`, and `LOG_LEVEL` consistently, mapping keys with an optional prefix (e.g. `MYAPP_LOG_LEVEL`).
- **Typed lookups & struct binding**: `Get*` and `Lookup*` helpers for strings, booleans, ints, floats, durations, and slices, plus `Unmarshal` / `UnmarshalKey` using `appconf`, `json`, `yaml`, or `toml` struct tags.
- **Secret redaction & concurrency**: Thread-safe `Config` with `Redacted()` to mask sensitive keys (`password`, `secret`, `token`, `api_key`, etc.).

## Requirements & Installation

Requires **Go 1.27+**.

```bash
go get github.com/dowhaus/appconf
```

## Quick Start

```go
package main

import (
	"fmt"

	"github.com/dowhaus/appconf"
)

func main() {
	cfg := appconf.New(appconf.WithEnvPrefix("MYAPP"))
	cfg.SetDefault("port", 8080)
	_ = cfg.LoadDotEnvIfExists(".env")
	_ = cfg.LoadFile("myapp.yaml")
	cfg.LoadEnv()
	cfg.SetFlag("env", "prod")

	fmt.Println("env:", cfg.GetString("env"))
	fmt.Println("port:", cfg.GetInt("port"))
	fmt.Println("timeout:", cfg.GetDuration("timeout"))
}
```

## Development

```bash
go test -race -cover ./...
go vet ./...
```

## License

Licensed under the [BSD 2-Clause License](LICENSE).

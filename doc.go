// Package appconf provides layered configuration loading and typed lookup
// across CLI flags, config files (JSON, YAML, TOML, .env), environment
// variables, and defaults.
//
// Values resolve according to [DefaultPrecedence] (from highest to lowest:
// [SourceFlag], [SourceFile], [SourceEnv], [SourceDotEnv], [SourceDefault]),
// which can be customized with [WithPrecedence].
//
// A [Config] is safe for concurrent use by multiple goroutines.
package appconf

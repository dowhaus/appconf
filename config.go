package appconf

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
)

// Source identifies the configuration layer that supplied a value.
type Source int

const (
	SourceNone Source = iota
	SourceDefault
	SourceDotEnv
	SourceEnv
	SourceFile
	SourceFlag
)

// String returns the human-readable name of the configuration source.
func (s Source) String() string {
	switch s {
	case SourceDefault:
		return "default"
	case SourceDotEnv:
		return "dotenv"
	case SourceEnv:
		return "env"
	case SourceFile:
		return "file"
	case SourceFlag:
		return "flag"
	default:
		return "none"
	}
}

// DefaultPrecedence defines the default resolution order from highest to lowest
// priority: CLI flags > config files > environment variables > .env > defaults.
var DefaultPrecedence = []Source{
	SourceFlag,
	SourceFile,
	SourceEnv,
	SourceDotEnv,
	SourceDefault,
}

// Option configures a Config instance.
type Option func(*Config)

// WithEnvPrefix sets the prefix used when mapping keys to environment variables.
// For example, prefix "MYAPP" maps key "log-level" to "MYAPP_LOG_LEVEL".
func WithEnvPrefix(prefix string) Option {
	return func(c *Config) {
		c.envPrefix = normalizePrefix(prefix)
	}
}

// WithSetEnv controls whether loading a config file or .env file also exports
// flat string keys into the process environment via os.Setenv.
func WithSetEnv(enabled bool) Option {
	return func(c *Config) {
		c.setEnv = enabled
	}
}

// WithEnvLookup overrides os.LookupEnv.
func WithEnvLookup(fn func(string) (string, bool)) Option {
	return func(c *Config) {
		if fn != nil {
			c.lookupEnv = fn
		}
	}
}

// WithEnvList overrides os.Environ.
func WithEnvList(fn func() []string) Option {
	return func(c *Config) {
		if fn != nil {
			c.environ = fn
		}
	}
}

// WithPrecedence overrides the source resolution order (highest priority first).
func WithPrecedence(order ...Source) Option {
	return func(c *Config) {
		if len(order) > 0 {
			c.precedence = append([]Source(nil), order...)
		}
	}
}

// Config holds layered configuration values and resolves them by precedence.
// All exported methods are safe for concurrent use.
type Config struct {
	mu         sync.RWMutex
	envPrefix  string
	setEnv     bool
	precedence []Source
	lookupEnv  func(string) (string, bool)
	environ    func() []string
	layers     map[Source]map[string]any
	rawKeys    map[string]string // normalized key -> preferred display key
}

// New creates an initialized Config instance.
func New(opts ...Option) *Config {
	c := &Config{
		precedence: append([]Source(nil), DefaultPrecedence...),
		lookupEnv:  os.LookupEnv,
		environ:    os.Environ,
		layers:     make(map[Source]map[string]any),
		rawKeys:    make(map[string]string),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// EnvPrefix returns the normalized environment variable prefix (without trailing underscore).
func (c *Config) EnvPrefix() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.envPrefix
}

// EnvVarName returns the environment variable name corresponding to key.
func (c *Config) EnvVarName(key string) string {
	c.mu.RLock()
	prefix := c.envPrefix
	c.mu.RUnlock()
	return envName(prefix, key)
}

var keyReplacer = strings.NewReplacer("-", "_", ".", "_", " ", "_")

func envName(prefix, key string) string {
	norm := strings.ToUpper(normalizeKey(key))
	if prefix == "" {
		return norm
	}
	return prefix + "_" + norm
}

func normalizePrefix(prefix string) string {
	return strings.ToUpper(strings.TrimRight(normalizeKey(prefix), "_"))
}

func normalizeKey(key string) string {
	return keyReplacer.Replace(strings.TrimSpace(strings.ToLower(key)))
}

// SetDefault sets a value in the SourceDefault layer.
func (c *Config) SetDefault(key string, val any) {
	c.Set(key, val, SourceDefault)
}

// SetFlag sets a value in the SourceFlag layer (highest precedence).
func (c *Config) SetFlag(key string, val any) {
	c.Set(key, val, SourceFlag)
}

// Set sets a value in the given source layer.
func (c *Config) Set(key string, val any, src Source) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setLocked(key, val, src)
}

func (c *Config) setLocked(key string, val any, src Source) {
	nk := normalizeKey(key)
	if nk == "" {
		return
	}
	if c.layers == nil {
		c.layers = make(map[Source]map[string]any)
	}
	if c.rawKeys == nil {
		c.rawKeys = make(map[string]string)
	}
	if _, ok := c.layers[src]; !ok {
		c.layers[src] = make(map[string]any)
	}
	c.layers[src][nk] = val
	if _, exists := c.rawKeys[nk]; !exists || src == SourceFlag || src == SourceDefault {
		c.rawKeys[nk] = key
	}
}

func (c *Config) effectivePrecedence() []Source {
	if len(c.precedence) == 0 {
		return DefaultPrecedence
	}
	return c.precedence
}

// LoadEnv imports environment variables matching EnvPrefix (or all environment
// variables if no prefix is configured) into the SourceEnv layer.
func (c *Config) LoadEnv() {
	c.mu.Lock()
	defer c.mu.Unlock()
	prefix := ""
	if c.envPrefix != "" {
		prefix = c.envPrefix + "_"
	}
	environ := c.environ
	if environ == nil {
		environ = os.Environ
	}
	for _, entry := range environ() {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if prefix != "" {
			if !strings.HasPrefix(strings.ToUpper(k), prefix) {
				continue
			}
			k = k[len(prefix):]
		}
		c.setLocked(k, v, SourceEnv)
	}
}

// Get returns the highest-precedence value for key and whether it was found.
func (c *Config) Get(key string) (any, bool) {
	val, src := c.lookup(key)
	return val, src != SourceNone
}

// SourceOf returns which Source provided the active value for key.
func (c *Config) SourceOf(key string) Source {
	_, src := c.lookup(key)
	return src
}

func (c *Config) lookup(key string) (any, Source) {
	nk := normalizeKey(key)
	if nk == "" {
		return nil, SourceNone
	}
	c.mu.RLock()
	defer c.mu.RUnlock()

	lookupEnv := c.lookupEnv
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}
	for _, src := range c.effectivePrecedence() {
		if m, ok := c.layers[src]; ok {
			if v, exists := m[nk]; exists {
				return v, src
			}
		}
		// Also perform live env lookup so env vars set after New() are visible.
		if src == SourceEnv {
			evName := envName(c.envPrefix, key)
			if v, ok := lookupEnv(evName); ok {
				return v, SourceEnv
			}
		}
	}
	return nil, SourceNone
}

// IsSet reports whether key has a value in any layer.
func (c *Config) IsSet(key string) bool {
	_, ok := c.Get(key)
	return ok
}

// All returns a merged snapshot of all known keys resolved by precedence.
func (c *Config) All() map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make(map[string]any)
	prec := c.effectivePrecedence()
	// Iterate lowest to highest precedence.
	for i := len(prec) - 1; i >= 0; i-- {
		src := prec[i]
		for nk, val := range c.layers[src] {
			out[c.rawKeys[nk]] = val
		}
	}
	return out
}

// Redacted returns All() with values masked for keys that look like secrets.
func (c *Config) Redacted() map[string]any {
	all := c.All()
	for k := range all {
		if isSensitiveKey(k) {
			all[k] = "[REDACTED]"
		}
	}
	return all
}

// ApplyToEnv exports all resolved scalar values to process environment
// variables using EnvVarName(key).
func (c *Config) ApplyToEnv() error {
	all := c.All()
	for _, k := range slices.Sorted(maps.Keys(all)) {
		if all[k] == nil {
			continue
		}
		ev := c.EnvVarName(k)
		if err := os.Setenv(ev, fmt.Sprint(all[k])); err != nil {
			return err
		}
	}
	return nil
}

func isSensitiveKey(key string) bool {
	k := strings.ToLower(key)
	for _, marker := range []string{"password", "passwd", "secret", "token", "api_key", "apikey", "private_key"} {
		if strings.Contains(k, marker) {
			return true
		}
	}
	return false
}

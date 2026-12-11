package appconf

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"go.yaml.in/yaml/v4"
)

// ParseJSON loads JSON configuration data into the SourceFile layer.
func ParseJSON(data []byte, opts ...Option) (*Config, error) {
	c := New(opts...)
	if err := c.ParseJSON(data); err != nil {
		return nil, err
	}
	return c, nil
}

// ParseYAML loads YAML configuration data into the SourceFile layer.
func ParseYAML(data []byte, opts ...Option) (*Config, error) {
	c := New(opts...)
	if err := c.ParseYAML(data); err != nil {
		return nil, err
	}
	return c, nil
}

// ParseTOML loads TOML configuration data into the SourceFile layer.
func ParseTOML(data []byte, opts ...Option) (*Config, error) {
	c := New(opts...)
	if err := c.ParseTOML(data); err != nil {
		return nil, err
	}
	return c, nil
}

// ParseDotEnv loads .env configuration data into the SourceDotEnv layer.
func ParseDotEnv(data []byte, opts ...Option) (*Config, error) {
	c := New(opts...)
	if err := c.ParseDotEnv(data); err != nil {
		return nil, err
	}
	return c, nil
}

// LoadFile detects the format by file extension (.json, .yaml, .yml, .toml,
// .env) and loads it into Config.
func (c *Config) LoadFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	base := strings.ToLower(filepath.Base(path))
	ext := strings.ToLower(filepath.Ext(path))

	switch {
	case ext == ".json":
		return c.ParseJSON(data)
	case ext == ".yaml" || ext == ".yml":
		return c.ParseYAML(data)
	case ext == ".toml":
		return c.ParseTOML(data)
	case ext == ".env" || strings.HasPrefix(base, ".env"):
		return c.ParseDotEnv(data)
	default:
		return fmt.Errorf("appconf: unsupported config file extension %q", ext)
	}
}

// LoadJSON reads a JSON file into the SourceFile layer.
func (c *Config) LoadJSON(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return c.ParseJSON(data)
}

// LoadYAML reads a YAML file into the SourceFile layer.
func (c *Config) LoadYAML(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return c.ParseYAML(data)
}

// LoadTOML reads a TOML file into the SourceFile layer.
func (c *Config) LoadTOML(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return c.ParseTOML(data)
}

// LoadDotEnv reads a .env file into the SourceDotEnv layer.
func (c *Config) LoadDotEnv(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return c.ParseDotEnv(data)
}

// LoadDotEnvIfExists loads path when present and ignores missing-file errors.
func (c *Config) LoadDotEnvIfExists(path string) error {
	err := c.LoadDotEnv(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// ParseJSON decodes JSON bytes into the SourceFile layer.
func (c *Config) ParseJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return fmt.Errorf("appconf: parse json: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return fmt.Errorf("appconf: parse json: unexpected trailing data")
	}
	return c.ingestMap(m, SourceFile)
}

// ParseYAML decodes YAML bytes into the SourceFile layer.
func (c *Config) ParseYAML(data []byte) error {
	var m map[string]any
	if err := yaml.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("appconf: parse yaml: %w", err)
	}
	return c.ingestMap(m, SourceFile)
}

// ParseTOML decodes TOML bytes into the SourceFile layer.
func (c *Config) ParseTOML(data []byte) error {
	var m map[string]any
	if err := toml.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("appconf: parse toml: %w", err)
	}
	return c.ingestMap(m, SourceFile)
}

// ParseDotEnv parses KEY=VALUE lines into the SourceDotEnv layer.
func (c *Config) ParseDotEnv(data []byte) error {
	entries, err := parseDotEnvLines(data)
	if err != nil {
		return fmt.Errorf("appconf: parse dotenv: %w", err)
	}

	c.mu.Lock()
	prefix := ""
	if c.envPrefix != "" {
		prefix = c.envPrefix + "_"
	}
	setEnv := c.setEnv
	for k, v := range entries {
		key := k
		if prefix != "" && strings.HasPrefix(strings.ToUpper(k), prefix) {
			key = k[len(prefix):]
		}
		c.setLocked(key, v, SourceDotEnv)
		if setEnv {
			// Preserve explicit dotenv key name when exporting to os.Environ.
			setEnvVar(k, v)
		}
	}
	c.mu.Unlock()
	return nil
}

func (c *Config) ingestMap(m map[string]any, src Source) error {
	if len(m) == 0 {
		return nil
	}
	flat := make(map[string]any)
	flattenMap("", m, flat)

	c.mu.Lock()
	setEnv := c.setEnv
	prefix := c.envPrefix
	for k, v := range flat {
		c.setLocked(k, v, src)
		if setEnv && v != nil {
			setEnvVar(envName(prefix, k), scalarString(v))
		}
	}
	c.mu.Unlock()
	return nil
}

func setEnvVar(key, val string) {
	if err := os.Setenv(key, val); err != nil {
		slog.Debug("setenv failed", "key", key, "err", err)
	}
}

func flattenMap(prefix string, src map[string]any, dst map[string]any) {
	for k, v := range src {
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		switch typed := v.(type) {
		case map[string]any:
			flattenMap(full, typed, dst)
		case map[any]any:
			converted := make(map[string]any, len(typed))
			for mk, mv := range typed {
				converted[fmt.Sprint(mk)] = mv
			}
			flattenMap(full, converted, dst)
		default:
			dst[full] = v
		}
	}
}

func parseDotEnvLines(data []byte) (map[string]string, error) {
	out := make(map[string]string)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: missing '='", lineNum)
		}
		k = strings.TrimSpace(k)
		if k == "" {
			return nil, fmt.Errorf("line %d: empty key", lineNum)
		}
		out[k] = parseDotEnvValue(strings.TrimSpace(v))
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseDotEnvValue(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		inner := v[1 : len(v)-1]
		r := strings.NewReplacer(`\n`, "\n", `\r`, "\r", `\t`, "\t", `\"`, `"`, `\\`, `\`)
		return r.Replace(inner)
	}
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return v[1 : len(v)-1]
	}
	if idx := strings.Index(v, " #"); idx >= 0 {
		v = strings.TrimSpace(v[:idx])
	}
	return v
}

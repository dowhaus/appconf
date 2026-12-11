package appconf_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dowhaus/appconf"
)

func TestPrecedenceFlagFileEnvDotEnvDefault(t *testing.T) {
	env := map[string]string{
		"MYAPP_ENV":     "from-env",
		"MYAPP_PORT":    "9000",
		"MYAPP_HOSTS":   "a,b,c",
		"MYAPP_TIMEOUT": "15s",
	}
	cfg := appconf.New(
		appconf.WithEnvPrefix("MYAPP"),
		appconf.WithEnvLookup(func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		}),
	)

	cfg.SetDefault("env", "default")
	cfg.SetDefault("only-default", "yes")
	if err := cfg.ParseDotEnv([]byte("MYAPP_ENV=dotenv\nDOTENV_ONLY=ok\n")); err != nil {
		t.Fatal(err)
	}
	if got := cfg.GetString("env"); got != "from-env" {
		t.Fatalf("env should beat dotenv: got %q", got)
	}
	if err := cfg.ParseJSON([]byte(`{"env":"from-file","workers":4}`)); err != nil {
		t.Fatal(err)
	}
	if got := cfg.GetString("env"); got != "from-file" {
		t.Fatalf("file should beat env: got %q", got)
	}
	cfg.SetFlag("env", "prod")
	if got := cfg.GetString("env"); got != "prod" {
		t.Fatalf("flag should beat file: got %q", got)
	}
	if got := cfg.SourceOf("env"); got != appconf.SourceFlag {
		t.Fatalf("unexpected source: %v", got)
	}
	if got := cfg.GetInt("port"); got != 9000 {
		t.Fatalf("expected 9000, got %d", got)
	}
	if got := cfg.GetDuration("timeout"); got != 15*time.Second {
		t.Fatalf("expected 15s, got %v", got)
	}
	if got := cfg.GetStrings("hosts"); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("unexpected hosts: %v", got)
	}
	if got := cfg.GetString("dotenv_only"); got != "ok" {
		t.Fatalf("expected dotenv_only=ok, got %q", got)
	}
}

func TestAllFormatsAndLoadFile(t *testing.T) {
	dir := t.TempDir()

	yamlPath := filepath.Join(dir, "app.yaml")
	if err := os.WriteFile(yamlPath, []byte("name: yaml-app\nports: [80, 443]\ndb:\n  host: db.local\n"), 0644); err != nil {
		t.Fatal(err)
	}
	tomlPath := filepath.Join(dir, "app.toml")
	if err := os.WriteFile(tomlPath, []byte("retries = 3\ndurations = [\"1s\", \"5s\"]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	jsonPath := filepath.Join(dir, "app.json")
	if err := os.WriteFile(jsonPath, []byte(`{"enabled":true,"ratio":1.5}`), 0644); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("# comment\nexport MYAPP_TOKEN=\"secret-123\"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := appconf.New(appconf.WithEnvPrefix("MYAPP"))
	for _, p := range []string{yamlPath, tomlPath, jsonPath, envPath} {
		if err := cfg.LoadFile(p); err != nil {
			t.Fatalf("LoadFile(%s): %v", p, err)
		}
	}

	if cfg.GetString("name") != "yaml-app" {
		t.Fatalf("name=%q", cfg.GetString("name"))
	}
	if cfg.GetString("db.host") != "db.local" {
		t.Fatalf("db.host=%q", cfg.GetString("db.host"))
	}
	if !reflect.DeepEqual(cfg.GetInts("ports"), []int{80, 443}) {
		t.Fatalf("ports=%v", cfg.GetInts("ports"))
	}
	if cfg.GetInt("retries") != 3 {
		t.Fatalf("retries=%d", cfg.GetInt("retries"))
	}
	if !reflect.DeepEqual(cfg.GetDurations("durations"), []time.Duration{time.Second, 5 * time.Second}) {
		t.Fatalf("durations=%v", cfg.GetDurations("durations"))
	}
	if !cfg.GetBool("enabled") || cfg.GetFloat64("ratio") != 1.5 {
		t.Fatalf("enabled=%v ratio=%v", cfg.GetBool("enabled"), cfg.GetFloat64("ratio"))
	}
	if cfg.GetString("token") != "secret-123" {
		t.Fatalf("token=%q", cfg.GetString("token"))
	}
	if red := cfg.Redacted(); red["TOKEN"] != "[REDACTED]" {
		t.Fatalf("expected token to be redacted, got %v", red)
	}
}

func TestParseJSONWithSetEnv(t *testing.T) {
	const key = "TEST_APPCONF_ENV"
	t.Cleanup(func() { _ = os.Unsetenv(key) })

	cfg, err := appconf.ParseJSON([]byte(`{"env":"prod"}`), appconf.WithEnvPrefix("TEST_APPCONF"), appconf.WithSetEnv(true))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GetString("env") != "prod" {
		t.Fatalf("expected prod, got %q", cfg.GetString("env"))
	}
	if got := os.Getenv(key); got != "prod" {
		t.Fatalf("expected os.Getenv(%s)=prod, got %q", key, got)
	}
}

func TestUnmarshalStruct(t *testing.T) {
	type dbCfg struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	type appCfg struct {
		Env     string        `yaml:"env"`
		Timeout time.Duration `json:"timeout"`
		Tags    []string      `toml:"tags"`
		DB      dbCfg         `json:"db"`
	}

	cfg, err := appconf.ParseYAML([]byte("env: staging\ntimeout: 30s\ntags: [a, b]\ndb:\n  host: pg.internal\n  port: 5432\n"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.SetFlag("db.port", 6432)

	var out appCfg
	if err := cfg.Unmarshal(&out); err != nil {
		t.Fatal(err)
	}
	if out.Env != "staging" || out.Timeout != 30*time.Second || out.DB.Host != "pg.internal" || out.DB.Port != 6432 {
		t.Fatalf("unexpected unmarshal: %+v", out)
	}
	if !reflect.DeepEqual(out.Tags, []string{"a", "b"}) {
		t.Fatalf("unexpected tags: %v", out.Tags)
	}
}

func TestAdditionalSourcesErrorsAndHelpers(t *testing.T) {
	cfg := appconf.New(
		appconf.WithEnvPrefix("APP"),
		appconf.WithEnvList(func() []string { return []string{"APP_REGION=us-west", "OTHER=ignore"} }),
		appconf.WithPrecedence(appconf.SourceFlag, appconf.SourceEnv, appconf.SourceFile, appconf.SourceDefault),
	)
	cfg.LoadEnv()
	if cfg.EnvPrefix() != "APP" || cfg.EnvVarName("log-level") != "APP_LOG_LEVEL" {
		t.Fatalf("unexpected prefix/env name: %q %q", cfg.EnvPrefix(), cfg.EnvVarName("log-level"))
	}
	if !cfg.IsSet("region") || cfg.GetString("region") != "us-west" {
		t.Fatalf("expected region=us-west, got %q", cfg.GetString("region"))
	}
	if cfg.SourceOf("region").String() != "env" || appconf.SourceNone.String() != "none" {
		t.Fatalf("unexpected source strings")
	}

	// LoadEnv wins over file under custom precedence.
	if err := cfg.ParseYAML([]byte("region: eu-central\ncount: 42\npi: 3.14\n")); err != nil {
		t.Fatal(err)
	}
	if cfg.GetString("region") != "us-west" {
		t.Fatalf("expected custom precedence env > file, got %q", cfg.GetString("region"))
	}
	if cfg.GetInt64("count") != 42 || cfg.GetFloat64("pi") != 3.14 {
		t.Fatalf("unexpected int64/float64: %d %v", cfg.GetInt64("count"), cfg.GetFloat64("pi"))
	}

	if err := cfg.LoadDotEnvIfExists(filepath.Join(t.TempDir(), "missing.env")); err != nil {
		t.Fatalf("missing dotenv should be ignored: %v", err)
	}
	if err := cfg.LoadFile(filepath.Join(t.TempDir(), "bad.ini")); err == nil {
		t.Fatal("expected error for missing/unsupported file")
	}
	if _, err := appconf.ParseTOML([]byte("valid = true")); err != nil {
		t.Fatal(err)
	}
	if _, err := appconf.ParseDotEnv([]byte("BAD_LINE_WITHOUT_EQ")); err == nil {
		t.Fatal("expected error on invalid dotenv line")
	}
	if err := cfg.ApplyToEnv(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Unsetenv("APP_REGION")
		_ = os.Unsetenv("APP_COUNT")
		_ = os.Unsetenv("APP_PI")
	})
	if os.Getenv("APP_COUNT") != "42" {
		t.Fatalf("expected APP_COUNT=42 after ApplyToEnv, got %q", os.Getenv("APP_COUNT"))
	}
}

func TestLoadHelpersConversionsAndErrors(t *testing.T) {
	dir := t.TempDir()
	jPath := filepath.Join(dir, "c.json")
	yPath := filepath.Join(dir, "c.yaml")
	tPath := filepath.Join(dir, "c.toml")
	_ = os.WriteFile(jPath, []byte(`{"b":"true","n":"7","f":2.5,"d":"2s","sl":["x","y"],"il":"1, 2","dl":"1s,2m"}`), 0644)
	_ = os.WriteFile(yPath, []byte("nested:\n  ok: 1\n  items: [10, 20]\n  waits: [3s]\n"), 0644)
	_ = os.WriteFile(tPath, []byte("num = 99\nsingle = 'quoted # keep'\n"), 0644)

	cfg := appconf.New()
	if err := cfg.LoadJSON(jPath); err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadYAML(yPath); err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadTOML(tPath); err != nil {
		t.Fatal(err)
	}

	if !cfg.GetBool("b") || cfg.GetInt("n") != 7 || cfg.GetFloat64("f") != 2.5 || cfg.GetDuration("d") != 2*time.Second {
		t.Fatalf("unexpected conversions")
	}
	if !reflect.DeepEqual(cfg.GetStrings("sl"), []string{"x", "y"}) {
		t.Fatalf("sl=%v", cfg.GetStrings("sl"))
	}
	if !reflect.DeepEqual(cfg.GetInts("il"), []int{1, 2}) {
		t.Fatalf("il=%v", cfg.GetInts("il"))
	}
	if !reflect.DeepEqual(cfg.GetDurations("dl"), []time.Duration{time.Second, 2 * time.Minute}) {
		t.Fatalf("dl=%v", cfg.GetDurations("dl"))
	}

	type nestedCfg struct {
		OK    bool            `yaml:"ok"`
		Items []int           `yaml:"items"`
		Waits []time.Duration `yaml:"waits"`
		Skip  string          `yaml:"-"`
	}
	var n nestedCfg
	if err := cfg.UnmarshalKey("nested", &n); err != nil {
		t.Fatal(err)
	}
	if !n.OK || !reflect.DeepEqual(n.Items, []int{10, 20}) || !reflect.DeepEqual(n.Waits, []time.Duration{3 * time.Second}) {
		t.Fatalf("unexpected UnmarshalKey: %+v", n)
	}

	// Verify all Source.String() values and error paths.
	for _, s := range []appconf.Source{appconf.SourceDefault, appconf.SourceDotEnv, appconf.SourceEnv, appconf.SourceFile, appconf.SourceFlag, appconf.SourceNone} {
		if s.String() == "" {
			t.Fatalf("empty string for source %d", s)
		}
	}
	cfg.SetDefault("bad", "not-a-number")
	if _, _, err := cfg.LookupInt("bad"); err == nil {
		t.Fatal("expected LookupInt error")
	}
	if _, _, err := cfg.LookupBool("bad"); err == nil {
		t.Fatal("expected LookupBool error")
	}
	if _, _, err := cfg.LookupDuration("bad"); err == nil {
		t.Fatal("expected LookupDuration error")
	}
	if _, _, err := cfg.LookupInts("bad"); err == nil {
		t.Fatal("expected LookupInts error")
	}
	if _, _, err := cfg.LookupDurations("bad"); err == nil {
		t.Fatal("expected LookupDurations error")
	}
	if err := cfg.Unmarshal(n); err == nil {
		t.Fatal("expected non-pointer Unmarshal error")
	}
	if err := cfg.LoadJSON(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("expected missing LoadJSON error")
	}
	if err := cfg.LoadYAML(filepath.Join(dir, "missing.yaml")); err == nil {
		t.Fatal("expected missing LoadYAML error")
	}
	if err := cfg.LoadTOML(filepath.Join(dir, "missing.toml")); err == nil {
		t.Fatal("expected missing LoadTOML error")
	}
}

type customStringer struct{}

func (customStringer) String() string { return "custom-str" }

func TestCoverageEdgeCasesAndErrors(t *testing.T) {
	t.Run("unset lookups and empty keys", func(t *testing.T) {
		cfg := appconf.New()
		cfg.Set("", "ignored", appconf.SourceDefault)
		if _, ok := cfg.Get(""); ok {
			t.Fatal("empty key should not be set")
		}
		if got := cfg.GetString("missing"); got != "" {
			t.Fatalf("expected empty string, got %q", got)
		}
		if _, ok, err := cfg.LookupBool("missing"); ok || err != nil {
			t.Fatalf("expected unset bool, got ok=%v err=%v", ok, err)
		}
		if _, ok, err := cfg.LookupInt("missing"); ok || err != nil {
			t.Fatalf("expected unset int, got ok=%v err=%v", ok, err)
		}
		if _, ok, err := cfg.LookupInt64("missing"); ok || err != nil {
			t.Fatalf("expected unset int64, got ok=%v err=%v", ok, err)
		}
		if _, ok, err := cfg.LookupFloat64("missing"); ok || err != nil {
			t.Fatalf("expected unset float64, got ok=%v err=%v", ok, err)
		}
		if _, ok, err := cfg.LookupDuration("missing"); ok || err != nil {
			t.Fatalf("expected unset duration, got ok=%v err=%v", ok, err)
		}
		if _, ok, err := cfg.LookupStrings("missing"); ok || err != nil {
			t.Fatalf("expected unset strings, got ok=%v err=%v", ok, err)
		}
		if _, ok, err := cfg.LookupInts("missing"); ok || err != nil {
			t.Fatalf("expected unset ints, got ok=%v err=%v", ok, err)
		}
		if _, ok, err := cfg.LookupDurations("missing"); ok || err != nil {
			t.Fatalf("expected unset durations, got ok=%v err=%v", ok, err)
		}
	})

	t.Run("scalar and slice conversions", func(t *testing.T) {
		cfg := appconf.New()
		cfg.SetDefault("str_num", json.Number("123"))
		cfg.SetDefault("str_float_num", json.Number("45.0"))
		cfg.SetDefault("str_bad_num", json.Number("nope"))
		cfg.SetDefault("str_stringer", customStringer{})
		cfg.SetDefault("str_bool", true)
		cfg.SetDefault("b_int", 1)
		cfg.SetDefault("b_i64", int64(0))
		cfg.SetDefault("b_f64", 1.5)
		cfg.SetDefault("b_jnum", json.Number("2"))
		cfg.SetDefault("b_bad_jnum", json.Number("x"))
		cfg.SetDefault("b_bad_type", struct{}{})
		cfg.SetDefault("i32", int32(32))
		cfg.SetDefault("u", uint(7))
		cfg.SetDefault("u64", uint64(8))
		cfg.SetDefault("f32", float32(1.25))
		cfg.SetDefault("i_bad_type", struct{}{})
		cfg.SetDefault("f_bad_type", struct{}{})
		cfg.SetDefault("dur_val", 5*time.Second)
		cfg.SetDefault("dur_int", int(1000))
		cfg.SetDefault("dur_i64", int64(2000))
		cfg.SetDefault("dur_f64", float64(3000))
		cfg.SetDefault("dur_jnum", json.Number("4000"))
		cfg.SetDefault("dur_bad_type", struct{}{})
		cfg.SetDefault("sl_str", []string{"a", "b"})
		cfg.SetDefault("sl_empty", "   ")
		cfg.SetDefault("sl_bad", 123)
		cfg.SetDefault("il_int", []int{4, 5})
		cfg.SetDefault("il_bad_any", []any{"1", "nope"})
		cfg.SetDefault("il_bad_type", 123)
		cfg.SetDefault("dl_dur", []time.Duration{time.Millisecond})
		cfg.SetDefault("dl_str", []string{"1s", "2s"})
		cfg.SetDefault("dl_bad_str", []string{"bad"})
		cfg.SetDefault("dl_bad_any", []any{"1s", "bad"})
		cfg.SetDefault("dl_bad_type", 123)

		if cfg.GetString("str_num") != "123" || cfg.GetString("str_stringer") != "custom-str" || cfg.GetString("str_bool") != "true" {
			t.Fatalf("unexpected GetString conversions")
		}
		if !cfg.GetBool("b_int") || cfg.GetBool("b_i64") || !cfg.GetBool("b_f64") || !cfg.GetBool("b_jnum") {
			t.Fatalf("unexpected GetBool conversions")
		}
		for _, k := range []string{"b_bad_jnum", "b_bad_type"} {
			if _, _, err := cfg.LookupBool(k); err == nil {
				t.Fatalf("expected error for %s", k)
			}
		}
		if cfg.GetInt("i32") != 32 || cfg.GetInt64("u") != 7 || cfg.GetInt64("u64") != 8 || cfg.GetInt64("b_f64") != 1 || cfg.GetInt64("str_num") != 123 || cfg.GetInt64("str_float_num") != 45 {
			t.Fatalf("unexpected int conversions")
		}
		if _, _, err := cfg.LookupInt64("str_bad_num"); err == nil {
			t.Fatal("expected LookupInt64 error on bad json.Number")
		}
		if _, _, err := cfg.LookupInt64("i_bad_type"); err == nil {
			t.Fatal("expected LookupInt64 error on struct")
		}
		if cfg.GetFloat64("f32") != 1.25 || cfg.GetFloat64("b_int") != 1 || cfg.GetFloat64("b_i64") != 0 || cfg.GetFloat64("str_num") != 123 {
			t.Fatalf("unexpected float conversions")
		}
		if _, _, err := cfg.LookupFloat64("f_bad_type"); err == nil {
			t.Fatal("expected LookupFloat64 error")
		}
		if cfg.GetDuration("dur_val") != 5*time.Second || cfg.GetDuration("dur_int") != 1000 || cfg.GetDuration("dur_i64") != 2000 || cfg.GetDuration("dur_f64") != 3000 || cfg.GetDuration("dur_jnum") != 4000 {
			t.Fatalf("unexpected duration conversions")
		}
		if _, _, err := cfg.LookupDuration("dur_bad_type"); err == nil {
			t.Fatal("expected LookupDuration error")
		}
		if !reflect.DeepEqual(cfg.GetStrings("sl_str"), []string{"a", "b"}) || cfg.GetStrings("sl_empty") != nil {
			t.Fatalf("unexpected strings slice")
		}
		if _, _, err := cfg.LookupStrings("sl_bad"); err == nil {
			t.Fatal("expected LookupStrings error")
		}
		if !reflect.DeepEqual(cfg.GetInts("il_int"), []int{4, 5}) {
			t.Fatalf("unexpected ints slice")
		}
		for _, k := range []string{"il_bad_any", "il_bad_type"} {
			if _, _, err := cfg.LookupInts(k); err == nil {
				t.Fatalf("expected LookupInts error for %s", k)
			}
		}
		if !reflect.DeepEqual(cfg.GetDurations("dl_dur"), []time.Duration{time.Millisecond}) ||
			!reflect.DeepEqual(cfg.GetDurations("dl_str"), []time.Duration{time.Second, 2 * time.Second}) {
			t.Fatalf("unexpected durations slice")
		}
		for _, k := range []string{"dl_bad_str", "dl_bad_any", "dl_bad_type"} {
			if _, _, err := cfg.LookupDurations(k); err == nil {
				t.Fatalf("expected LookupDurations error for %s", k)
			}
		}
	})

	t.Run("env, dotenv, and parser error paths", func(t *testing.T) {
		cfg := appconf.New(
			appconf.WithEnvList(func() []string { return []string{"NOEQUALS", "PLAIN=val"} }),
		)
		cfg.LoadEnv()
		if cfg.GetString("plain") != "val" {
			t.Fatalf("expected plain=val, got %q", cfg.GetString("plain"))
		}

		if _, err := appconf.ParseJSON([]byte("{")); err == nil {
			t.Fatal("expected ParseJSON error")
		}
		if _, err := appconf.ParseYAML([]byte(":\n\t[invalid")); err == nil {
			t.Fatal("expected ParseYAML error")
		}
		if _, err := appconf.ParseTOML([]byte("= missing key")); err == nil {
			t.Fatal("expected ParseTOML error")
		}
		if err := cfg.ParseJSON([]byte("{}")); err != nil {
			t.Fatalf("empty JSON object should succeed: %v", err)
		}
		if _, err := appconf.ParseDotEnv([]byte("=val")); err == nil {
			t.Fatal("expected empty key dotenv error")
		}
		if err := cfg.ParseDotEnv([]byte("A=\"line1\\nline2\"\nB='raw'\nC=plain # comment\n")); err != nil {
			t.Fatal(err)
		}
		if cfg.GetString("a") != "line1\nline2" || cfg.GetString("b") != "raw" || cfg.GetString("c") != "plain" {
			t.Fatalf("unexpected dotenv parsing: a=%q b=%q c=%q", cfg.GetString("a"), cfg.GetString("b"), cfg.GetString("c"))
		}
		if err := cfg.LoadDotEnv(filepath.Join(t.TempDir(), "missing.env")); err == nil {
			t.Fatal("expected LoadDotEnv error")
		}
		envDir := t.TempDir()
		envFile := filepath.Join(envDir, ".env.custom")
		if err := os.WriteFile(envFile, []byte("CUSTOM_DOTENV=ok\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := cfg.LoadDotEnv(envFile); err != nil || cfg.GetString("custom_dotenv") != "ok" {
			t.Fatalf("expected LoadDotEnv to succeed, got %v", err)
		}
		if err := cfg.LoadDotEnvIfExists(envDir); err == nil {
			t.Fatal("expected LoadDotEnvIfExists error on directory")
		}
		badExt := filepath.Join(envDir, "bad.ini")
		if err := os.WriteFile(badExt, []byte("a=1\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := cfg.LoadFile(badExt); err == nil {
			t.Fatal("expected unsupported extension error")
		}
		const dotenvSetEnvKey = "TEST_APPCONF_DOTENV_EXPORT"
		t.Cleanup(func() { _ = os.Unsetenv(dotenvSetEnvKey) })
		dotCfg, err := appconf.ParseDotEnv([]byte(dotenvSetEnvKey+"=yes\n"), appconf.WithSetEnv(true))
		if err != nil {
			t.Fatal(err)
		}
		if dotCfg.GetString(dotenvSetEnvKey) != "yes" || os.Getenv(dotenvSetEnvKey) != "yes" {
			t.Fatalf("expected ParseDotEnv WithSetEnv export")
		}
		// Large line triggers scanner error in parseDotEnvLines.
		huge := "KEY=" + strings.Repeat("a", 70*1024)
		if err := cfg.ParseDotEnv([]byte(huge)); err == nil {
			t.Fatal("expected scanner token too long error")
		}
	})

	t.Run("nested map and unmarshal edge cases", func(t *testing.T) {
		cfg := appconf.New()
		cfg.SetDefault("nested", map[any]any{"k": "v"})
		cfg.SetDefault("f32", "1.5")
		cfg.SetDefault("i16", "16")
		cfg.SetDefault("flag", true)
		cfg.SetDefault("dur", "2s")
		cfg.SetDefault("bad_dur", "nope")
		cfg.SetDefault("bad_bool", "nope")
		cfg.SetDefault("bad_int", "nope")
		cfg.SetDefault("bad_float", "nope")
		cfg.SetDefault("bad_slice", "nope")
		cfg.SetDefault("bad_slice_str", 123)
		cfg.SetDefault("bad_kind", "x")
		cfg.SetDefault("unsup_slice", []string{"a"})
		cfg.SetDefault("sub.val", "hello")

		if err := cfg.ParseYAML([]byte("a:\n  b: c\nnested_int:\n  1: one\n")); err != nil {
			t.Fatal(err)
		}
		if cfg.GetString("nested_int.1") != "one" {
			t.Fatalf("expected nested_int.1=one, got %q", cfg.GetString("nested_int.1"))
		}

		type Embedded struct {
			Val string `appconf:"val"`
		}
		type Target struct {
			Embedded
			F32        float32       `appconf:"f32"`
			I16        int16         `appconf:"i16"`
			Flag       bool          `appconf:"flag"`
			Dur        time.Duration `appconf:"dur"`
			unexported string
			Skip       string `appconf:"-"`
		}

		var out Target
		if err := cfg.UnmarshalKey("sub", &out); err != nil {
			t.Fatal(err)
		}
		cfg.SetDefault("val", "top")
		if err := cfg.Unmarshal(&out); err != nil {
			t.Fatal(err)
		}
		if out.F32 != 1.5 || out.I16 != 16 || !out.Flag || out.Dur != 2*time.Second || out.Val != "top" || out.unexported != "" {
			t.Fatalf("unexpected Target unmarshal: %+v", out)
		}

		var nilPtr *Target
		if err := cfg.Unmarshal(nilPtr); err == nil {
			t.Fatal("expected nil pointer error")
		}
		nonStruct := 42
		if err := cfg.Unmarshal(&nonStruct); err == nil {
			t.Fatal("expected non-struct pointer error")
		}

		for _, tc := range []struct {
			name string
			dst  any
		}{
			{"bad_dur", &struct {
				X time.Duration `appconf:"bad_dur"`
			}{}},
			{"bad_bool", &struct {
				X bool `appconf:"bad_bool"`
			}{}},
			{"bad_int", &struct {
				X int `appconf:"bad_int"`
			}{}},
			{"bad_float", &struct {
				X float64 `appconf:"bad_float"`
			}{}},
			{"bad_kind", &struct {
				X map[string]string `appconf:"bad_kind"`
			}{}},
			{"bad_slice_ints", &struct {
				X []int `appconf:"bad_slice"`
			}{}},
			{"bad_slice_strs", &struct {
				X []string `appconf:"bad_slice_str"`
			}{}},
			{"bad_slice_durs", &struct {
				X []time.Duration `appconf:"bad_slice"`
			}{}},
			{"unsup_slice", &struct {
				X []struct{} `appconf:"unsup_slice"`
			}{}},
		} {
			if err := cfg.Unmarshal(tc.dst); err == nil {
				t.Fatalf("%s: expected error", tc.name)
			}
		}

		type NestedErr struct {
			Inner struct {
				X int `appconf:"bad_int"`
			} `appconf:"inner"`
		}
		cfg.SetDefault("inner.bad_int", "nope")
		var ne NestedErr
		if err := cfg.Unmarshal(&ne); err == nil {
			t.Fatal("expected nested struct unmarshal error")
		}

		// Ensure envName with empty prefix works and ApplyToEnv sorts keys deterministically.
		noPrefix := appconf.New()
		noPrefix.SetDefault("appconf_cov_z", "1")
		noPrefix.SetDefault("appconf_cov_a", "2")
		noPrefix.SetDefault("appconf_cov_nil", nil)
		t.Cleanup(func() {
			_ = os.Unsetenv("APPCONF_COV_Z")
			_ = os.Unsetenv("APPCONF_COV_A")
		})
		if err := noPrefix.ApplyToEnv(); err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(os.Getenv("APPCONF_COV_A")) != "2" {
			t.Fatalf("expected APPCONF_COV_A=2")
		}
		badEnvCfg := appconf.New()
		badEnvCfg.SetDefault("bad=key", "1")
		if err := badEnvCfg.ApplyToEnv(); err == nil {
			t.Fatal("expected ApplyToEnv error for invalid env var name")
		}
	})

	t.Run("code review fixes", func(t *testing.T) {
		// Zero-value Config is safe without New().
		var zero appconf.Config
		zero.SetDefault("k", "v")
		zero.LoadEnv()
		if zero.GetString("k") != "v" || zero.All()["k"] != "v" {
			t.Fatalf("unexpected zero-value Config behavior: %v", zero.All())
		}

		// Prefix normalization strips trailing separators after replacer.
		pCfg := appconf.New(appconf.WithEnvPrefix("my-app-"))
		if pCfg.EnvPrefix() != "MY_APP" {
			t.Fatalf("expected MY_APP, got %q", pCfg.EnvPrefix())
		}

		// Trailing JSON data is rejected.
		if _, err := appconf.ParseJSON([]byte(`{"a":1} trailing`)); err == nil {
			t.Fatal("expected ParseJSON error on trailing data")
		}

		// JSON null values are skipped during Unmarshal and WithSetEnv export.
		const nullEnvKey = "TEST_APPCONF_NULL_KEY"
		t.Cleanup(func() { _ = os.Unsetenv(nullEnvKey) })
		nullCfg, err := appconf.ParseJSON([]byte(`{"null_key":null,"keep":"ok"}`), appconf.WithEnvPrefix("TEST_APPCONF"), appconf.WithSetEnv(true))
		if err != nil {
			t.Fatal(err)
		}
		if _, exists := os.LookupEnv(nullEnvKey); exists {
			t.Fatal("nil JSON value should not be exported to env")
		}
		type NullTarget struct {
			NullKey string `json:"null_key"`
			Keep    string `json:"keep"`
		}
		nt := NullTarget{NullKey: "preset"}
		if err := nullCfg.Unmarshal(&nt); err != nil {
			t.Fatal(err)
		}
		if nt.NullKey != "preset" || nt.Keep != "ok" {
			t.Fatalf("expected NullKey preserved as preset, got %+v", nt)
		}

		// Additional integer widths, overflow checks, uints, slices, and tagged embedded structs.
		type TagList []string
		type EmbeddedTagged struct {
			Host string `appconf:"host"`
		}
		type ReviewTarget struct {
			EmbeddedTagged `appconf:"db"`
			Tags           TagList   `appconf:"tags"`
			I64s           []int64   `appconf:"i64s"`
			F64s           []float64 `appconf:"f64s"`
			Bools          []bool    `appconf:"bools"`
			U              uint      `appconf:"u"`
			U8             uint8     `appconf:"u8"`
			U16            uint16    `appconf:"u16"`
			U32            uint32    `appconf:"u32"`
			U64            uint64    `appconf:"u64"`
		}
		rc := appconf.New()
		rc.SetDefault("db.host", "pg.local")
		rc.SetDefault("tags", "x, y")
		rc.SetDefault("i64s", []int64{10, 20})
		rc.SetDefault("f64s", "1.5, 2.5")
		rc.SetDefault("bools", "true, false")
		rc.SetDefault("u", uint(1))
		rc.SetDefault("u8", uint8(8))
		rc.SetDefault("u16", uint16(16))
		rc.SetDefault("u32", uint32(32))
		rc.SetDefault("u_from_u64", uint64(64))
		rc.SetDefault("u64", json.Number("64"))
		rc.SetDefault("u_from_int", 7)
		rc.SetDefault("u_from_i64", int64(9))
		rc.SetDefault("u_from_f64", float64(11))
		rc.SetDefault("u_from_str", "12")
		rc.SetDefault("u_from_jnum_huge", json.Number("18446744073709551615"))
		rc.SetDefault("i8_val", int8(8))
		rc.SetDefault("i16_val", int16(16))
		rc.SetDefault("f32_val", float32(3.5))
		rc.SetDefault("int64_slice_for_ints", []int64{1, 2, 3})

		if rc.GetInt64("i8_val") != 8 || rc.GetInt64("i16_val") != 16 || rc.GetInt64("u8") != 8 || rc.GetInt64("u16") != 16 || rc.GetInt64("u32") != 32 || rc.GetInt64("f32_val") != 3 {
			t.Fatalf("unexpected integer conversions")
		}
		if !reflect.DeepEqual(rc.GetInts("int64_slice_for_ints"), []int{1, 2, 3}) {
			t.Fatalf("unexpected GetInts from []int64: %v", rc.GetInts("int64_slice_for_ints"))
		}

		var rt ReviewTarget
		if err := rc.Unmarshal(&rt); err != nil {
			t.Fatal(err)
		}
		if rt.Host != "pg.local" || !reflect.DeepEqual(rt.Tags, TagList{"x", "y"}) ||
			!reflect.DeepEqual(rt.I64s, []int64{10, 20}) ||
			!reflect.DeepEqual(rt.F64s, []float64{1.5, 2.5}) ||
			!reflect.DeepEqual(rt.Bools, []bool{true, false}) ||
			rt.U != 1 || rt.U8 != 8 || rt.U16 != 16 || rt.U32 != 32 || rt.U64 != 64 {
			t.Fatalf("unexpected ReviewTarget: %+v", rt)
		}

		// uint64/uint -> int64 overflow errors.
		rc.SetDefault("too_big_u", uint(math.MaxUint64))
		rc.SetDefault("too_big_u64", uint64(math.MaxUint64))
		if _, _, err := rc.LookupInt64("too_big_u"); err == nil {
			t.Fatal("expected uint overflow error")
		}
		if _, _, err := rc.LookupInt64("too_big_u64"); err == nil {
			t.Fatal("expected uint64 overflow error")
		}

		// Signed/unsigned/float overflow & negative-uint & invalid uint64 conversions.
		rc.SetDefault("neg_int", -1)
		rc.SetDefault("neg_i64", int64(-2))
		rc.SetDefault("neg_f64", float64(-3.0))
		rc.SetDefault("neg_jnum", json.Number("-4"))
		rc.SetDefault("bad_uint_type", struct{}{})
		rc.SetDefault("big_i8", 300)
		rc.SetDefault("big_u8", 300)
		rc.SetDefault("big_f32", math.MaxFloat64)

		for _, tc := range []struct {
			name string
			dst  any
		}{
			{"neg_int", &struct {
				X uint `appconf:"neg_int"`
			}{}},
			{"neg_i64", &struct {
				X uint `appconf:"neg_i64"`
			}{}},
			{"neg_f64", &struct {
				X uint `appconf:"neg_f64"`
			}{}},
			{"neg_jnum", &struct {
				X uint `appconf:"neg_jnum"`
			}{}},
			{"bad_uint_type", &struct {
				X uint `appconf:"bad_uint_type"`
			}{}},
			{"big_i8", &struct {
				X int8 `appconf:"big_i8"`
			}{}},
			{"big_u8", &struct {
				X uint8 `appconf:"big_u8"`
			}{}},
			{"big_f32", &struct {
				X float32 `appconf:"big_f32"`
			}{}},
		} {
			if err := rc.Unmarshal(tc.dst); err == nil {
				t.Fatalf("%s: expected error", tc.name)
			}
		}

		var uExtra struct {
			A uint   `appconf:"u_from_int"`
			B uint64 `appconf:"u_from_i64"`
			C uint64 `appconf:"u_from_f64"`
			D uint64 `appconf:"u_from_str"`
			E uint64 `appconf:"u_from_jnum_huge"`
			F uint64 `appconf:"u_from_u64"`
		}
		if err := rc.Unmarshal(&uExtra); err != nil {
			t.Fatal(err)
		}
		if uExtra.A != 7 || uExtra.B != 9 || uExtra.C != 11 || uExtra.D != 12 || uExtra.E != math.MaxUint64 || uExtra.F != 64 {
			t.Fatalf("unexpected uExtra: %+v", uExtra)
		}

		// Invalid conversion returns zero value while logging, and invalid env export keys are tolerated.
		rc.SetDefault("bad_int_lookup", "not-an-int")
		if got := rc.GetInt("bad_int_lookup"); got != 0 {
			t.Fatalf("expected 0 on invalid int, got %d", got)
		}
		if _, err := appconf.ParseJSON([]byte(`{"bad=key":"1"}`), appconf.WithSetEnv(true)); err != nil {
			t.Fatalf("unexpected ParseJSON error: %v", err)
		}
	})
}

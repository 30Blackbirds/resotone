package deploycheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// These tests keep what an operator reads true (US-R387 AC-2): every setting the
// server reads is in the README and in .env.example, which say which ones are
// secret, and compose.yml passes on what .env.example offers. The settings are
// read from the source, so a new one fails here until it is documented.
// Studio's own are tested in studio/test/settings.test.ts.

var (
	settingName = regexp.MustCompile(`^[A-Z][A-Z0-9]*(_[A-Z0-9]+)+$`)
	readmeRow   = regexp.MustCompile("(?m)^\\| `([A-Z0-9_]+)` \\| [^|]+ \\| (yes|no) \\| [^|]+ \\|$")
	envLine     = regexp.MustCompile(`^(# )?([A-Z][A-Z0-9_]+)=`)
)

// notSettings are programs and packages of the tests: nobody runs them in an
// installation.
var notSettings = []string{"cmd/resotone-e2efake", "internal/e2efake", "internal/testpg", "internal/testfake"}

// goSettings reads every setting from the server's source: each name that is
// read by itself, and each name in a table of settings. secrets are the ones
// config.Secret reads. readIn is where the environment is read at all.
func goSettings(t *testing.T) (all, secrets, readIn []string) {
	t.Helper()
	visit := func(path string, f *ast.File) {
		consts := map[string]ast.Expr{} // of this file, such as appCodeKey
		ast.Inspect(f, func(n ast.Node) bool {
			if v, ok := n.(*ast.ValueSpec); ok && len(v.Names) == len(v.Values) {
				for i, name := range v.Names {
					consts[name.Name] = v.Values[i]
				}
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				fn := ""
				switch f := n.Fun.(type) {
				case *ast.Ident:
					fn = f.Name
				case *ast.SelectorExpr:
					fn = f.Sel.Name
				}
				if fn == "Getenv" || fn == "LookupEnv" || fn == "Environ" {
					readIn = append(readIn, filepath.ToSlash(filepath.Dir(path)))
				}
				reads := []string{"Getenv", "LookupEnv", "getenv", "getenvOptional", "getint", "secretSetting", "Secret"}
				if !slices.Contains(reads, fn) {
					return true
				}
				for _, a := range n.Args {
					if id, ok := a.(*ast.Ident); ok && consts[id.Name] != nil {
						a = consts[id.Name]
					}
					if name, ok := literal(a); ok && name == strings.ToUpper(name) && name != "" {
						all = append(all, name)
						if strings.HasPrefix(strings.ToLower(fn), "secret") {
							secrets = append(secrets, name)
						}
						break // the rest are defaults
					}
				}
			case *ast.BasicLit:
				if s, ok := literal(n); ok && settingName.MatchString(s) {
					all = append(all, s)
				}
			}
			return true
		})
	}
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join("..", "..", dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(filepath.Join("..", ".."), path)
			if err != nil {
				return err
			}
			if d.IsDir() && slices.Contains(notSettings, filepath.ToSlash(rel)) {
				return fs.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err == nil {
				visit(rel, f)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return unique(all), unique(secrets), unique(readIn)
}

func literal(e ast.Expr) (string, bool) {
	l, ok := e.(*ast.BasicLit)
	if !ok || l.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(l.Value)
	return s, err == nil
}

func unique(s []string) []string {
	slices.Sort(s)
	return slices.Compact(s)
}

// shipped reads a file at the root of the repository.
func shipped(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", name)) //nolint:gosec // a fixed name
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// envExample is every setting in .env.example: offered is false for one that
// is only shown (# NAME=), secret is true under a "# Secret" comment.
type envSetting struct{ offered, secret bool }

func envExample(t *testing.T) map[string]envSetting {
	t.Helper()
	got := map[string]envSetting{}
	secret := false
	for line := range strings.Lines(shipped(t, ".env.example")) {
		m := envLine.FindStringSubmatch(line)
		switch {
		case m != nil:
			got[m[2]] = envSetting{offered: m[1] == "", secret: secret}
			secret = false
		case strings.HasPrefix(line, "# Secret"):
			secret = true
		case !strings.HasPrefix(line, "#"):
			secret = false
		}
	}
	return got
}

// inEnv is the name an operator writes in .env for a setting: compose.yml sets
// some from another one, such as RESONANS_EDITOR_URL from EDITOR_URL.
func inEnv(compose, name string) string {
	if m := regexp.MustCompile(`(?m)^\s+` + name + `: \$\{([A-Z0-9_]+)`).FindStringSubmatch(compose); m != nil {
		return m[1]
	}
	return name
}

func TestEverySettingIsDocumented(t *testing.T) {
	all, secrets, _ := goSettings(t)
	if len(all) < 80 || !slices.Contains(all, "PORT") || !slices.Contains(all, "RESONANS_THEME_INK") {
		t.Fatalf("read %d settings from the source, want all of them: %v", len(all), all)
	}
	for _, name := range []string{
		"BUNNY_STORAGE_KEY", "DATABASE_URL", "RESONANS_APP_CODE_KEY", "RESONANS_PREVIEW_SECRET",
		"RESONANS_SMTP_PASSWORD", "RESONANS_WEBHOOK_KEY", "RESOTONE_API_KEY", "RESOTONE_DELIVERY_TOKEN",
	} {
		if !slices.Contains(secrets, name) {
			t.Errorf("%s cannot come from a file: read it with config.Secret", name)
		}
	}
	readme := map[string]string{}
	for _, m := range readmeRow.FindAllStringSubmatch(shipped(t, "README.md"), -1) {
		if _, twice := readme[m[1]]; twice {
			t.Errorf("%s is twice in README.md", m[1])
		}
		readme[m[1]] = m[2]
	}
	env, compose := envExample(t), shipped(t, "compose.yml")
	for _, name := range all {
		secret := slices.Contains(secrets, name)
		if want := map[bool]string{true: "yes", false: "no"}[secret]; readme[name] != want {
			t.Errorf("%s: README.md, \"Every setting\", says secret %q, want %q", name, readme[name], want)
		}
		if e, ok := env[inEnv(compose, name)]; !ok || e.secret != secret {
			t.Errorf("%s: .env.example has it: %t, marked \"# Secret\": %t, want %t", name, ok, e.secret, secret)
		}
	}
}

// A setting an operator fills in .env and compose.yml does not pass on would do
// nothing, without a word.
func TestComposePassesOnWhatTheExampleOffers(t *testing.T) {
	compose := shipped(t, "compose.yml")
	n := 0
	for name, e := range envExample(t) {
		if !e.offered {
			continue
		}
		n++
		if !strings.Contains(compose, "${"+name) {
			t.Errorf("%s is in .env.example, and compose.yml does not use it", name)
		}
	}
	if n < 70 {
		t.Errorf("read %d settings from .env.example", n)
	}
}

// US-R387 AC-7: settings are read when a program starts. Only these packages
// read the environment, so nothing that answers a request can pick up, or set,
// another value: a changed setting takes a restart.
func TestOnlyTheStartReadsTheEnvironment(t *testing.T) {
	_, _, readIn := goSettings(t)
	want := []string{"cmd/resotone", "internal/app", "internal/config", "internal/observability"}
	if !slices.Equal(readIn, want) {
		t.Errorf("the environment is read in %v, want only %v", readIn, want)
	}
}

package dbtls

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var guardedTokens = []string{"TLSConfig", "InsecureSkipVerify", "pgx.Connect(", "pgxpool.New("}

func guardedToken(line string) string {
	for _, token := range guardedTokens {
		if strings.Contains(line, token) {
			return token
		}
	}
	return ""
}

func TestGuard_DBConfigIsBuiltOnlyInDbtls(t *testing.T) {
	serviceRoot := filepath.Join("..", "..")
	own, err := filepath.Abs(".")
	if err != nil {
		t.Fatalf("resolve the dbtls directory: %v", err)
	}
	scanned := 0
	err = filepath.WalkDir(serviceRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if abs, err := filepath.Abs(path); err == nil && abs == own {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		scanned++
		for i, line := range strings.Split(string(src), "\n") {
			if token := guardedToken(line); token != "" {
				t.Errorf("%s:%d: %q outside internal/dbtls", path, i+1, token)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", serviceRoot, err)
	}
	if scanned == 0 {
		t.Fatal("scanned no Go file: the walk root is wrong")
	}
}

func TestGuard_ScannerFlagsEachToken(t *testing.T) {
	for line, want := range map[string]string{
		"\tcfg.TLSConfig = nil":                              "TLSConfig",
		"\treturn &tls.Config{InsecureSkipVerify: true}":     "InsecureSkipVerify",
		"\tconn, err := pgx.Connect(ctx, url)":               "pgx.Connect(",
		"\tpool, err := pgxpool.New(ctx, url)":               "pgxpool.New(",
		"\tconn, err := pgx.ConnectConfig(ctx, cfg)":         "",
		"\tpool, err := pgxpool.NewWithConfig(ctx, poolCfg)": "",
	} {
		if got := guardedToken(line); got != want {
			t.Errorf("guardedToken(%q) = %q, want %q", line, got, want)
		}
	}
}

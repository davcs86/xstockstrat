package lifecycle_test

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"log/slog"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/xstockstrat/ingest/internal/lifecycle"
	"github.com/xstockstrat/ingest/internal/testdata"
)

type key struct{}

func TestJobContextOutlivesTheRequestAndEndsWithTheProcess(t *testing.T) {
	life, stop := context.WithCancel(context.Background())
	defer stop()
	request, cancel := context.WithTimeout(context.WithValue(context.Background(), key{}, "trio"), time.Hour)
	job := lifecycle.JobContext(life, request)
	cancel()
	if job.Err() != nil || job.Value(key{}) != "trio" {
		t.Errorf("after the request ended: err %v, value %v", job.Err(), job.Value(key{}))
	}
	if _, set := job.Deadline(); set {
		t.Error("the job inherited the request's deadline")
	}
	child, done := context.WithTimeout(job, time.Hour)
	defer done()
	stop()
	<-child.Done()
	if job.Err() == nil || !errors.Is(child.Err(), context.Canceled) {
		t.Errorf("after the process stopped: job %v, child %v", job.Err(), child.Err())
	}
}

func TestGuard(t *testing.T) {
	boom := errors.New("boom")
	live := context.Background()
	done, stop := context.WithCancel(live)
	stop()
	if err := lifecycle.Guard(live, func() error { return boom }); !errors.Is(err, boom) {
		t.Errorf("an error came back as %v", err)
	}
	logs := testdata.CaptureLogs(t)
	if err := lifecycle.Guard(live, func() error { panic("aargh") }); err == nil || err.Error() != "aargh" {
		t.Errorf("a panic came back as %v", err)
	}
	if logs.Count(slog.LevelError, "recovered panic") != 1 {
		t.Error("a recovered panic must log its stack")
	}
	ran := false
	if err := lifecycle.Guard(done, func() error { ran = true; return nil }); !errors.Is(err, lifecycle.ErrStopped) || ran {
		t.Errorf("a stopped context: %v, ran %v", err, ran)
	}
	for name, end := range map[string]func() error{"success": func() error { return nil }, "error": func() error { return boom }, "panic": func() error { panic("x") }} {
		ctx, cancel := context.WithCancel(live)
		if err := lifecycle.Guard(ctx, func() error { cancel(); return end() }); !errors.Is(err, lifecycle.ErrStopped) {
			t.Errorf("stopped during %s: %v", name, err)
		}
	}
	// A timeout derived for one call is that call's failure, not a shutdown.
	err := lifecycle.Guard(live, func() error {
		call, cancel := context.WithTimeout(live, 0)
		defer cancel()
		<-call.Done()
		return call.Err()
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a derived timeout came back as %v", err)
	}
}

func TestBestEffort(t *testing.T) {
	logs := testdata.CaptureLogs(t)
	ctx, cancel := context.WithCancel(context.Background())
	if err := lifecycle.BestEffort(ctx, "failed to x", func() error { return errors.New("boom") }); err != nil {
		t.Errorf("a failure was not swallowed: %v", err)
	}
	if err := lifecycle.BestEffort(ctx, "failed to y", func() error { cancel(); return errors.New("late") }); !errors.Is(err, lifecycle.ErrStopped) {
		t.Errorf("stopped: %v", err)
	}
	if logs.Count(slog.LevelWarn, "failed to x: boom") != 1 || len(logs.Records()) != 1 {
		t.Errorf("logs = %v", logs.Records())
	}
}

var bestEffortLog = regexp.MustCompile(`failed to (emit|record|touch)`)

// inside reports whether n lies in the arguments of a call to a function or method named name.
func inside(file *ast.File, n ast.Node, name string) (found bool) {
	ast.Inspect(file, func(outer ast.Node) bool {
		if call, ok := outer.(*ast.CallExpr); ok && call.Lparen < n.Pos() && n.End() <= call.Rparen {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
				found = true
			}
		}
		return !found
	})
	return found
}

// Work that detaches itself from the process's lifetime would write to a closed pool, and a second
// swallow helper would hide a cancellation (D-22, D-23).
func TestOnlyLifecycleDetachesContextsAndSwallowsErrors(t *testing.T) {
	banned := map[string]bool{"context.Background": true, "context.TODO": true, "context.WithoutCancel": true}
	scanned := 0
	for _, pkg := range []string{"backfill", "handoff", "poller", "signals", "service"} {
		err := filepath.WalkDir(filepath.Join("..", pkg), func(path string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && pkg == "service" {
				return nil // created in a later step
			}
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			scanned++
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.BasicLit:
					if bestEffortLog.MatchString(n.Value) && !inside(file, n, "BestEffort") {
						t.Errorf("%s: a swallowed failure outside lifecycle.BestEffort", fset.Position(n.Pos()))
					}
				case *ast.SelectorExpr:
					if pkg, ok := n.X.(*ast.Ident); ok && banned[pkg.Name+"."+n.Sel.Name] {
						t.Errorf("%s: %s.%s", fset.Position(n.Pos()), pkg.Name, n.Sel.Name)
					}
				case *ast.CallExpr:
					if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "recover" {
						t.Errorf("%s: recover outside lifecycle", fset.Position(n.Pos()))
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 10 {
		t.Errorf("only %d files scanned", scanned)
	}
}

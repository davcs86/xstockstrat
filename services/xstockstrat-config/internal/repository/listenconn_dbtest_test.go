//go:build dbtest

package repository

import (
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/config/internal/feed"
)

func listen(t *testing.T, pool *pgxpool.Pool, channel string) feed.Conn {
	t.Helper()
	conn, err := AcquireListener(pool)(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Listen(context.Background(), channel); err != nil {
		t.Fatal(err)
	}
	return conn
}

// The feed waits on this connection with a deadline for as long as the service runs, and sends its
// heartbeats on it: neither may lose a notification or the connection.
func TestDB_ListenerSurvivesExpiredWaitsAndItsOwnNotifies(t *testing.T) {
	db := admin(t)
	pool, _ := testPool(t)
	channel := "c" + random()
	conn := listen(t, pool, channel)
	defer conn.Close()

	const total = 200
	padding := strings.Repeat("x", 6000)
	go func() {
		for i := range total {
			_, _ = db.Exec(context.Background(), notifySQL, channel, fmt.Sprintf("%d %s", i, padding))
			if i%10 == 0 {
				time.Sleep(3 * time.Millisecond)
			}
		}
	}()
	expirations, beats, next := 0, 0, 0
	for give := time.Now().Add(30 * time.Second); next < total || expirations < 20; {
		if time.Now().After(give) {
			t.Fatalf("%d notifications, %d expirations", next, expirations)
		}
		n, expired, err := conn.Wait(context.Background(), time.Now().Add(500*time.Microsecond))
		if err != nil {
			t.Fatal(err)
		}
		if expired {
			if expirations++; expirations%2 == 0 && beats < 10 {
				beats++
				if err := conn.Notify(context.Background(), channel, "beat"); err != nil {
					t.Fatal(err)
				}
			}
			continue
		}
		if n.Payload == "beat" {
			continue
		}
		if n.Channel != channel || n.Payload != fmt.Sprintf("%d %s", next, padding) {
			t.Fatalf("notification %d is %.20q on %s", next, n.Payload, n.Channel)
		}
		next++
	}
	if conn.Broken() || beats < 10 {
		t.Errorf("broken %v after %d beats", conn.Broken(), beats)
	}
}

func TestDB_WaitReportsHowItEnded(t *testing.T) {
	db := admin(t)
	pool, application := testPool(t)
	conn := listen(t, pool, "c"+random())
	if n, expired, err := conn.Wait(context.Background(), time.Now()); n != nil || !expired || err != nil {
		t.Errorf("a passed deadline: %v, %v, %v", n, expired, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	if _, expired, err := conn.Wait(ctx, time.Now().Add(guard)); expired || err == nil {
		t.Errorf("a cancelled wait: expired %v, err %v", expired, err)
	}
	conn.Close()

	conn = listen(t, pool, "c"+random())
	defer conn.Close()
	time.AfterFunc(20*time.Millisecond, func() {
		_, _ = db.Exec(context.Background(), `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE application_name = $1`, application)
	})
	_, expired, err := conn.Wait(context.Background(), time.Now().Add(guard))
	if expired || err == nil || err.Error() != "terminating connection due to administrator command" || !conn.Broken() {
		t.Errorf("a terminated backend: expired %v, err %v, broken %v", expired, err, conn.Broken())
	}
}

func TestDB_TheListenerCountsAgainstThePool(t *testing.T) { // AC-21
	db := admin(t)
	pool, application := testPool(t)
	repo := New(pool)
	connections := func() int {
		return scan[int](t, db, `SELECT count(*) FROM pg_stat_activity WHERE application_name = $1`, application)
	}
	for range 3 {
		conn := listen(t, pool, "c"+random())
		done := make(chan error, 8)
		for range cap(done) {
			go func() {
				_, err := repo.Namespace(context.Background(), "platform", "staging")
				done <- err
			}()
		}
		for range cap(done) {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
		if n := connections(); n != 2 {
			t.Errorf("%d connections, want 2", n)
		}
		conn.Close()
		if !conn.Broken() {
			t.Error("a session that still listens went back to the pool")
		}
	}
}

func TestDB_APoolOfOneLeavesNoneForQueries(t *testing.T) {
	t.Setenv("DB_POOL_MAX", "1")
	pool, _ := testPool(t)
	conn := listen(t, pool, "c"+random())
	done := make(chan error, 1)
	go func() {
		_, err := New(pool).Namespace(context.Background(), "platform", "staging")
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("a query ran beside the listener: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	conn.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(guard):
		t.Error("the freed connection did not serve the query")
	}
}

// silentProxy forwards to the database until muted; then it accepts bytes and answers nothing, as a
// peer that vanished does.
func silentProxy(t *testing.T, target string) (address string, mute *atomic.Bool) {
	t.Helper()
	mute = &atomic.Bool{}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	go func() {
		for {
			client, err := lis.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", target)
			if err != nil {
				_ = client.Close()
				continue
			}
			muted := mute.Load
			startedMuted := muted()
			pump := func(dst, src net.Conn) {
				defer func() { _ = dst.Close() }()
				buf := make([]byte, 32<<10)
				for {
					n, err := src.Read(buf)
					if err != nil {
						return
					}
					// Only connections from before the silence are dead: a new one reaches a live server.
					if muted() && !startedMuted {
						_, _ = io.Discard.Write(buf[:n])
						continue
					}
					if _, err := dst.Write(buf[:n]); err != nil {
						return
					}
				}
			}
			go pump(server, client)
			go pump(client, server)
		}
	}()
	return lis.Addr().String(), mute
}

func TestDB_AVanishedPeerDoesNotBlockAReload(t *testing.T) {
	cfgPool := admin(t)
	target := net.JoinHostPort(cfgPool.Config().ConnConfig.Host, fmt.Sprint(cfgPool.Config().ConnConfig.Port))
	address, mute := silentProxy(t, target)
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := testPool(t, func(cfg *pgxpool.Config) {
		cfg.ConnConfig.Host = host
		_, _ = fmt.Sscan(port, &cfg.ConnConfig.Port)
		cfg.ConnConfig.Fallbacks = nil
	})
	repo := New(pool)
	read := func() error {
		_, err := repo.Namespace(context.Background(), "platform", "staging")
		return err
	}
	if err := read(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond) // idle for over a second, the pool pings before it hands it out
	mute.Store(true)
	started := time.Now()
	err = read()
	if took := time.Since(started); took > 20*time.Second {
		t.Errorf("the read took %v (err %v)", took, err)
	}
	if err != nil {
		if err := read(); err != nil {
			t.Errorf("the pool did not recover: %v", err)
		}
	}
}

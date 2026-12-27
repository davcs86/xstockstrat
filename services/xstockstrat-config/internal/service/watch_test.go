package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/testdata"
)

func TestWatchConfig(t *testing.T) { // AC-1, AC-4
	r := newRig(t, rowsOf(testdata.LimitRows())...)
	s := watch(t, r.as(), &configv1.WatchConfigRequest{Namespace: acme, ClientId: "node-acme-1", Environment: staging})
	first := s.want(snapshot)
	want := &configv1.ConfigSnapshot{
		Namespace: acme, Version: first.GetVersion(),
		Values:      map[string]*configv1.ConfigValue{"limits.max": integer(5), "feature.on": {Value: &configv1.ConfigValue_BoolVal{BoolVal: true}}},
		ChangedKeys: []string{"limits.max", "feature.on"}, UpdateType: snapshot, Environment: staging, TradingMode: -1, //nolint:staticcheck // on the wire
	}
	if !proto.Equal(first, want) {
		t.Errorf("got  %v\nwant %v", first, want)
	}
	if line := r.logs.want(t, "New WatchConfig subscriber"); line["clientId"] != "node-acme-1" || line["env"] != "staging" || line["namespace"] != acme {
		t.Errorf("log = %v", line)
	}

	if _, err := r.as().SetConfig(asAdmin(t), set("limits.max", integer(7))); err != nil {
		t.Fatal(err)
	}
	next := s.want(delta)
	if next.GetValues()["limits.max"].GetIntVal() != 7 || len(next.GetValues()) != 2 || next.GetVersion() == first.GetVersion() {
		t.Errorf("DELTA = %v", next)
	}
}

func TestWatchConfigForAUser(t *testing.T) { // AC-5
	r := newRig(t, global("ui.theme", "string", "light"), global("ui.theme", "string", "dark", owned("u-7")), global("ui.theme", "string", "blue", owned("u-8")))
	// Unlike the unary reads, a subscription is not bound to its caller.
	recv, err := r.as().WatchConfig(with(t, "x-user-id", "u-8"), &configv1.WatchConfigRequest{Namespace: acme, UserId: "u-7"})
	if err != nil {
		t.Fatal(err)
	}
	if got := (&stream{t, recv}).want(snapshot).GetValues()["ui.theme"].GetStringVal(); got != "dark" {
		t.Errorf("ui.theme = %q, want dark", got)
	}
}

func TestAFailedWatchEndsWithAStatus(t *testing.T) { // AC-24
	r := newRig(t, global("k", "string", "x"))
	r.db.failing("user u-7", errBoom)
	_, err := watch(t, r.as(), &configv1.WatchConfigRequest{Namespace: acme, UserId: "u-7"}).next()
	wantStatus(t, err, codes.Internal, "Internal error: boom")

	r.db.failing("user u-7", nil)
	s := watch(t, r.as(), &configv1.WatchConfigRequest{Namespace: acme, UserId: "u-7"})
	s.want(snapshot)
	r.db.failing("user u-7", errBoom)
	if _, err := r.as().SetConfig(asAdmin(t), set("k", text("y"))); err != nil {
		t.Fatal(err)
	}
	_, err = s.next()
	wantStatus(t, err, codes.Internal, "Internal error: boom")
}

// Feature 409 AC-1, AC-2: a migration or an UPDATE can still store such a row.
func TestABadIntRowAffectsOnlyItsKey(t *testing.T) {
	const skipped = "config row skipped: its value is not an int64"
	r := newRig(t, global("n", "int", "abc"), global("k", "string", "x"), global("m", "int", "5"))
	own := global("m", "int", "")
	own.userID = "u-7"
	r.db.mu.Lock()
	r.db.rows = append(r.db.rows, own)
	r.db.mu.Unlock()

	if line := r.logs.want(t, skipped); line["level"] != "ERROR" || line["namespace"] != acme || line["key"] != "n" || line["env"] != "staging" || line["userId"] != nil {
		t.Errorf("log = %v", line)
	}
	for _, userID := range []string{"", "u-7"} {
		snap, err := r.as().GetConfig(with(t), get(acme, userID))
		if err != nil {
			t.Fatal(err)
		}
		first := watch(t, r.as(), &configv1.WatchConfigRequest{Namespace: acme, UserId: userID}).want(snapshot)
		for _, s := range []*configv1.ConfigSnapshot{snap, first} {
			if v := s.GetValues(); len(v) != 2 || v["k"].GetStringVal() != "x" || v["m"].GetIntVal() != 5 {
				t.Errorf("reading %q: %v", userID, s)
			}
		}
		if !slices.Equal(first.GetChangedKeys(), []string{"k", "m"}) {
			t.Errorf("reading %q: changed_keys %v", userID, first.GetChangedKeys())
		}
	}
	lines := r.logs.records(t, skipped)
	if last := lines[len(lines)-1]; last["key"] != "m" || last["userId"] != "u-7" {
		t.Errorf("log of the user's row = %v", last)
	}
	if strings.Contains(r.logs.all(), "abc") {
		t.Error("the value was logged")
	}
}

func TestALeavingClientIsOnlyADisconnect(t *testing.T) {
	r := newRig(t, global("k", "string", "x"))
	ctx, cancel := context.WithCancel(context.Background())
	recv, err := r.as().WatchConfig(ctx, &configv1.WatchConfigRequest{Namespace: acme})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := recv.Recv(); err != nil {
		t.Fatal(err)
	}
	cancel()
	for deadline := time.Now().Add(guard); len(r.logs.records(t, "Subscriber disconnected")) == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the disconnect was not logged")
		}
	}
	if n := len(r.logs.records(t, "WatchConfig subscriber terminated")); n != 0 {
		t.Error("a disconnect was reported as a failure")
	}
}

// A client that never reads fills its transport window; everyone else must not notice.
func TestAClientThatStopsReadingDelaysNobody(t *testing.T) {
	r := newRig(t, global("k", "string", ""))
	stuck := watch(t, r.as(), &configv1.WatchConfigRequest{Namespace: acme})
	fast := watch(t, r.as(), &configv1.WatchConfigRequest{Namespace: acme})
	fast.want(snapshot)
	const changes = 40
	last := ""
	for i := range changes {
		last = fmt.Sprintf("%08d%0*d", i, 16<<10, 0)
		if _, err := r.as().SetConfig(asAdmin(t), set("k", text(last))); err != nil {
			t.Fatal(err)
		}
		if got := fast.want(delta).GetValues()["k"].GetStringVal(); got != last {
			t.Fatalf("change %d: the reading client got %.8q", i, got)
		}
	}
	stuck.want(snapshot)
	for i := range changes {
		if got := stuck.want(delta).GetValues()["k"].GetStringVal(); got[:8] != fmt.Sprintf("%08d", i) {
			t.Fatalf("the slow client's message %d is %.8q", i, got)
		}
	}
}

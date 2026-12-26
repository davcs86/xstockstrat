package service

import (
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/testdata"
)

func TestListSignalSources(t *testing.T) {
	h := newHarness(t)
	seed(h.store)
	seen := time.Now()
	h.store.sources[1].LastSeenAt, h.store.sources[1].SignalsFed = &seen, 1
	h.store.sources[1].OriginTemplateID, h.store.sources[1].OriginTemplateVersion = new("tpl-sys"), new(int32(1))
	h.store.latest = map[string]int32{"tpl-sys": 3}
	resp := must(h.ListSignalSources(asUser(t), &ingestv1.ListSignalSourcesRequest{IncludeInactive: true, OwnerUserId: "u-9"}))(t)
	testdata.Same(t, h.store.All(), []string{"Sources u-7 0 true", "LatestTemplateVersions [tpl-sys]"})
	if len(resp.GetSources()) != 2 {
		t.Fatalf("sources = %v, want the caller's and the system's", resp.GetSources())
	}
	news := resp.GetSources()[1]
	if news.GetHealth() != ingestv1.SourceHealthStatus_SOURCE_HEALTH_STATUS_LIVE || news.GetSignalsFed() != 1 || !news.GetLastSeenAt().AsTime().Equal(seen) {
		t.Errorf("health of a source that just fed = %v", news)
	}
	if o := news.GetOrigin(); o.GetTemplateVersion() != 1 || o.GetLatestVersion() != 3 || !o.GetUpdateAvailable() {
		t.Errorf("origin = %v, want an available update to 3", o)
	}
}

func TestListSignalSourcesWithoutTemplatesReadsNoVersions(t *testing.T) {
	h := newHarness(t)
	seed(h.store)
	must(h.ListSignalSources(asUser(t), &ingestv1.ListSignalSourcesRequest{}))(t)
	testdata.Same(t, h.store.All(), []string{"Sources u-7 0 false"})
}

func TestAdminListOfAnotherOwnersSources(t *testing.T) {
	h := newHarness(t)
	seed(h.store)
	resp := must(h.ListSignalSources(asAdmin(t), &ingestv1.ListSignalSourcesRequest{OwnerUserId: "u-9"}))(t)
	if len(resp.GetSources()) != 1 || resp.GetSources()[0].GetSlug() != "theirs" {
		t.Errorf("sources = %v, want u-9's alone", resp.GetSources())
	}
	event := `event audit.admin_read {"admin_id":"u-1","object_ids":["theirs"],"object_kind":"signal_source"}`
	testdata.Same(t, h.store.All(), []string{"Sources u-9 1 false", event, event})
}

func TestManageSignalSource(t *testing.T) {
	h := newHarness(t)
	seed(h.store)
	call := func(req *ingestv1.ManageSignalSourceRequest) *ingestv1.SignalSource {
		t.Helper()
		return must(h.ManageSignalSource(asUser(t), req))(t).GetSource()
	}
	created := call(manage(register, "mine", func(r *ingestv1.ManageSignalSourceRequest) {
		r.Source.DisplayName, r.CredentialsRef = "Mine", "ingest.k"
	}))
	if created.GetUserId() != "u-7" || created.GetDisplayName() != "Mine" || !created.GetActive() || !created.GetHasCredentials() || created.GetReliabilityWeight() != 1 {
		t.Errorf("registered = %v", created)
	}
	if got := call(manage(deactivate, "mine")); got.GetActive() {
		t.Errorf("deactivated = %v", got)
	}
	// Another owner's slug does not reserve it.
	if got := call(manage(register, "theirs")); got.GetUserId() != "u-7" {
		t.Errorf("registered over a foreign user's slug = %v", got)
	}
	updated := call(manage(update, "mine", func(r *ingestv1.ManageSignalSourceRequest) {
		r.Source.DisplayName, r.Source.SourceType = "Renamed", "ignored"
		r.UpdateMask = &fieldmaskpb.FieldMask{Paths: []string{"display_name"}}
	}))
	if updated.GetDisplayName() != "Renamed" || updated.GetSourceType() != "derived" || !updated.GetHasCredentials() || updated.GetActive() {
		t.Errorf("masked update = %v, want only the name changed", updated)
	}
	if got := call(manage(reactivate, "mine")); !got.GetActive() {
		t.Errorf("reactivated = %v", got)
	}
	legacy := &ingestv1.ManageSignalSourceRequest{Operation: "deactivate", Source: &ingestv1.SignalSource{Slug: "mine"}} //nolint:staticcheck // legacy field
	if got := call(legacy); got.GetActive() {
		t.Errorf("legacy deactivate = %v", got)
	}
}

func TestSystemOwnerManagesItsOwnSources(t *testing.T) {
	h := newHarness(t)
	seed(h.store)
	ctx := caller(t, "system", "", "x-internal-caller", "analysis-fundsignal")
	got := must(h.ManageSignalSource(ctx, manage(deactivate, "fundamentals")))(t).GetSource()
	if got.GetUserId() != "system" || got.GetActive() {
		t.Errorf("source = %v", got)
	}
	_, err := h.ManageSignalSource(ctx, manage(update, "gone"))
	wantStatus(t, err, codes.NotFound, "source 'gone' not found")
}

func TestTemplates(t *testing.T) {
	h := newHarness(t)
	seed(h.store)
	list := must(h.ListTemplates(asUser(t), &ingestv1.ListTemplatesRequest{}))(t).GetTemplates()
	if len(list) != 3 || !list[0].GetMeta().GetReadOnly() || list[1].GetMeta().GetReadOnly() || list[0].GetPayload().GetSlug() != "from-tpl" {
		t.Errorf("templates = %v", list)
	}
	made := must(h.ManageTemplate(asAdmin(t), template(create, "new")))(t)
	if m := made.GetMeta(); m.GetTemplateId() != "new" || m.GetVersion() != 1 || made.GetPayload().GetDisplayName() != "Feed" {
		t.Errorf("created = %v", made)
	}
	if calls := h.store.Matching("CreateTemplate"); len(calls) != 1 || calls[0] != `CreateTemplate new by u-1: {"display_name": "Feed", "source_type": "derived"}` {
		t.Errorf("stored template = %v", calls)
	}
	changed := must(h.ManageTemplate(asAdmin(t), template(updateTemplate, "tpl-own")))(t)
	if m := changed.GetMeta(); m.GetName() != "N" || m.GetDescription() != "D" || m.GetVersion() != 2 {
		t.Errorf("updated = %v", changed)
	}
	if gone := must(h.ManageTemplate(asAdmin(t), template(retire, "tpl-own")))(t); !gone.GetMeta().GetRetired() {
		t.Errorf("retired = %v", gone)
	}
}

func TestInstantiateTemplate(t *testing.T) {
	h := newHarness(t)
	seed(h.store)
	reader := testdata.MeterReader(t)
	for slug, want := range map[string]string{"": "from-tpl", "mine": "mine"} {
		got := must(h.InstantiateTemplate(asUser(t), &ingestv1.InstantiateTemplateRequest{TemplateId: "tpl-sys", Slug: slug, CredentialsRef: "ingest.k"}))(t)
		o := got.GetOrigin()
		if got.GetSlug() != want || got.GetUserId() != "u-7" || !got.GetHasCredentials() ||
			o.GetTemplateId() != "tpl-sys" || o.GetTemplateVersion() != 3 || o.GetLatestVersion() != 3 || o.GetUpdateAvailable() {
			t.Errorf("instance = %v, want %q from tpl-sys at version 3", got, want)
		}
	}
	_, _ = h.InstantiateTemplate(asUser(t), &ingestv1.InstantiateTemplateRequest{TemplateId: "gone"})
	h.store.Fail("RegisterSource", errDB)
	_, _ = h.InstantiateTemplate(asUser(t), &ingestv1.InstantiateTemplateRequest{TemplateId: "tpl-sys", Slug: "x"})
	// The database failure has no outcome: 2 + 1.
	for outcome, want := range map[string]int{"ok": 2, "not_found": 1} {
		if n := testdata.CounterValue(t, reader, "template.instantiate", "outcome", outcome); n != want {
			t.Errorf("outcome %q counted %d times, want %d", outcome, n, want)
		}
	}
	if n := testdata.CounterValue(t, reader, "template.instantiate", "service", "ingest"); n != 3 {
		t.Errorf("%d outcomes counted, want 3", n)
	}
}

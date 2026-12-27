package delivery

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/push"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/testutil"
	"github.com/xstockstrat/notify/internal/urlrule"
)

// wireRequest is one request as it crossed the socket. A push body is encrypted, so only its length counts.
type wireRequest struct {
	Line       string            `json:"line"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body,omitempty"`
	BodyLength int               `json:"body_length,omitempty"`
}

// defaultHeaders are the only ones FR-10(n) lets differ.
var defaultHeaders = []string{"user-agent", "accept", "accept-language", "accept-encoding", "sec-fetch-mode", "connection"}

// wireServer records raw requests; the first answer to /v1/enqueue is a 429.
func wireServer(t *testing.T, ca *testutil.CA) (port string, requests <-chan wireRequest) {
	t.Helper()
	lis, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{ca.Leaf("localhost")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	_, port, _ = net.SplitHostPort(lis.Addr().String())
	seen := make(chan wireRequest, 16)
	limited := make(chan struct{}, 1)
	limited <- struct{}{}
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				for r := bufio.NewReader(conn); ; {
					request, ok := readWire(r, port)
					if !ok {
						return
					}
					seen <- request
					answer := "HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"
					if strings.HasPrefix(request.Line, "POST /v1/enqueue ") {
						select {
						case <-limited:
							answer = "HTTP/1.1 429 Too Many\r\nRetry-After: 120\r\nContent-Length: 0\r\n\r\n"
						default:
						}
					}
					if _, err := io.WriteString(conn, answer); err != nil {
						return
					}
				}
			}()
		}
	}()
	return port, seen
}

// readWire keeps the request line as sent: http.ReadRequest is given a copy for the framing only.
func readWire(r *bufio.Reader, port string) (wireRequest, bool) {
	var head bytes.Buffer
	for !bytes.HasSuffix(head.Bytes(), []byte("\r\n\r\n")) {
		line, err := r.ReadSlice('\n')
		if err != nil {
			return wireRequest{}, false
		}
		head.Write(line)
	}
	lines := strings.Split(strings.TrimSuffix(head.String(), "\r\n\r\n"), "\r\n")
	out := wireRequest{Line: lines[0], Headers: map[string]string{}}
	for _, line := range lines[1:] {
		name, value, _ := strings.Cut(line, ":")
		value = strings.ReplaceAll(strings.TrimSpace(value), port, "{{port}}")
		if token, isVAPID := strings.CutPrefix(value, "vapid t="); isVAPID && strings.Contains(token, ", k=") {
			value = "vapid t={{jwt}}, k={{key}}"
		}
		out.Headers[strings.ToLower(name)] = value
	}
	request, err := http.ReadRequest(bufio.NewReader(io.MultiReader(&head, r)))
	if err != nil {
		return wireRequest{}, false
	}
	body := make([]byte, request.ContentLength)
	if _, err := io.ReadFull(request.Body, body); err != nil {
		return wireRequest{}, false
	}
	if request.Header.Get("Content-Encoding") != "" {
		out.BodyLength = len(body)
	} else {
		out.Body = string(body)
	}
	return out, true
}

// oneDevice is a push store with a single subscription.
type oneDevice struct{ repository.Subscription }

func (o oneDevice) SubscriptionsOf(context.Context, []string) ([]repository.Subscription, error) {
	return []repository.Subscription{o.Subscription}, nil
}
func (oneDevice) DeleteSubscription(context.Context, string) (bool, error) { return false, nil }

// AC-12, AC-13, AC-14, AC-18: every outbound request against the bytes Node wrote for the same input.
func TestWire_MatchesNode(t *testing.T) {
	var golden struct {
		Provenance map[string]string        `json:"provenance"`
		Requests   map[string][]wireRequest `json:"requests"`
	}
	raw, err := os.ReadFile("../testdata/golden/wire.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Requests) != 5 || golden.Provenance["base_sha"] == "" || golden.Provenance["node_image"] == "" {
		t.Fatalf("%d channels, provenance %v", len(golden.Requests), golden.Provenance)
	}

	testutil.CaptureLogs(t)
	ca := testutil.NewCA(t)
	port, requests := wireServer(t, ca)
	origin := "https://localhost:" + port
	fetch := outbound.NewFetch(ca.Pool())
	cfg := testutil.Config(map[string]any{"commsgun.enqueue_url": origin + "/v1/enqueue", "fanout.email_provider": "commsgun",
		"commsgun.app_id": "xstockstrat-staging", "commsgun.to_email": "to@example.com", "fanout.sendgrid_from_email": "from@example.com",
		"fanout.sendgrid_to_email": "to@example.com", "webhook.allowed_origins": "localhost:" + port})
	// Node saw the same alert.
	a := &notifyv1.Alert{AlertId: "0f8fad5b-d9cb-469f-a165-70867728950e", Severity: 2, Category: "trade", Title: "Tä<&>\r\nx", Body: "B \"q\" \u2028😀",
		SourceService: "analysis", TargetUserId: "u-7", CreatedAt: timestamppb.New(time.Date(2026, 12, 25, 6, 55, 7, 84e6, time.UTC)),
		Context: &structpb.Struct{Fields: map[string]*structpb.Value{"symbol": structpb.NewStringValue("AAPL"), "conviction": structpb.NewNumberValue(0.9)}}}
	check := func(channel string) {
		t.Helper()
		for i, want := range golden.Requests[channel] {
			var got wireRequest
			select {
			case got = <-requests:
			case <-time.After(10 * time.Second):
				t.Fatalf("%s: request %d did not arrive", channel, i)
			}
			for _, name := range defaultHeaders {
				delete(got.Headers, name)
				delete(want.Headers, name)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s, request %d:\n got %+v\nwant %+v", channel, i, got, want)
			}
		}
		if len(requests) != 0 {
			t.Errorf("%s: more requests than Node sent", channel)
		}
	}

	sendgrid := NewSendGrid(cfg, " sendgrid-key\n", fetch)
	sendgrid.url, _ = urlrule.Parse(origin + "/v3/mail/send")
	queue := &fakeQueue{route: email.RouteAttempt}
	NewFanout(cfg, NewSlack(" "+origin+"/services/T0/B0/x?y=1\n", fetch), sendgrid, queue).Admit(t.Context(), a)(t.Context())
	check("slack")

	mail := email.Render(payloadOf(a))
	sendgrid.Send(t.Context(), mail, a.GetAlertId())
	check("sendgrid")

	for range 2 {
		outbox := &fakeOutbox{rows: []repository.QueuedEmail{{ID: "1", AlertID: a.GetAlertId(), Recipient: "to@example.com", Subject: mail.Subject, Text: mail.Text}}}
		w := NewCommsgunWorker(cfg, outbox, &fakeKey{kind: email.KeyPresent, value: "commsgun-key"}, NewCommsgun(cfg, fetch), sendgrid, nil)
		w.Tick(t.Context())
		w.running.Wait()
	}
	check("commsgun")

	hooks := &fakeWebhooks{rows: []repository.Delivery{{ID: "1", IdempotencyKey: "backfill:j1:done", CallbackURL: "HTTPS://LOCALHOST:" + port + "/a/../hook%20é?q=1#f",
		EventName: "backfill.done", PayloadJSON: `{"b":"<&>` + "\u2028" + `","10":1,"9":2,"a":1e21}`, SourceService: "xstockstrat-ingest",
		CreatedAt: time.Date(2026, 12, 25, 6, 55, 7, 148e6, time.UTC)}}}
	w := NewWebhookWorker(cfg, hooks, fetch, &urlrule.Checker{}, nil, "staging")
	w.Tick(t.Context())
	w.running.Wait()
	check("webhook")

	// An endpoint has no port, so this request reaches the server through the dial and names no port.
	for i := range golden.Requests["push"] {
		golden.Requests["push"][i].Headers["host"] = "localhost"
	}
	toServer := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, "127.0.0.1:"+port)
	}
	browser := testutil.NewBrowser(t)
	server, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	device := oneDevice{repository.Subscription{ID: "s", Endpoint: "https://localhost/push/abc?x=1", P256dh: browser.P256dh, Auth: browser.Auth}}
	pusher, err := push.NewDispatcher(cfg, device, nil, outbound.NewPushVia(toServer, ca.Pool()), push.Keys{
		Subject: "mailto:ops@example.com", Public: encode(server.PublicKey().Bytes()), Private: encode(server.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	pusher.Dispatch(t.Context(), a)
	check("push")
}

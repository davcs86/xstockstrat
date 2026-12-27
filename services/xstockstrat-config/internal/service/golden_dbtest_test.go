//go:build dbtest

package service

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/feed"
)

const servicePath = "/xstockstrat.config.v1.ConfigService/"

// goldenPlayer runs the steps of one transcript against a config service.
type goldenPlayer struct {
	admin   *pgxpool.Pool
	connect func(sans ...string) *grpc.ClientConn
	prefix  string
	symbols *goldenSymbols
	streams map[string]*goldenStream
	// stale: something was written since the service was last known to serve every write.
	stale bool
	mark  int
}

func newGoldenPlayer(admin *pgxpool.Pool, connect func(sans ...string) *grpc.ClientConn) *goldenPlayer {
	return &goldenPlayer{
		admin: admin, connect: connect, prefix: "g" + randomHex(), streams: map[string]*goldenStream{},
		symbols: &goldenSymbols{started: time.Now(), versions: map[string]string{}},
	}
}

type goldenStream struct {
	step     goldenStep
	cancel   context.CancelFunc
	messages chan *configv1.ConfigSnapshot
	ended    chan error
}

// appendCodec appends raw bytes to the encoded request.
type appendCodec struct{ raw []byte }

func (appendCodec) Name() string { return "proto" }
func (c appendCodec) Marshal(v any) ([]byte, error) {
	data, err := proto.Marshal(v.(proto.Message))
	return append(data, c.raw...), err
}
func (appendCodec) Unmarshal(data []byte, v any) error {
	return proto.Unmarshal(data, v.(proto.Message))
}

func (p *goldenPlayer) play(s goldenStep) (map[string]any, error) {
	override := s.Go
	s, err := p.expand(s)
	if err != nil {
		return nil, err
	}
	survives := override != nil && override.N > 0
	if survives {
		s.N, s.Ending = override.N, false
	}
	var result map[string]any
	switch s.Kind {
	case "sql":
		err = p.sql(s)
	case "call":
		result, err = p.call(s)
		if override != nil && override.Letter == "409" && s.RPC == "SetConfig" && err == nil {
			err = p.storeAnyway(s)
		}
	case "open":
		err = p.open(s)
	case "await":
		result, err = p.await(s)
		if survives && err == nil {
			result["code"], result["message"] = 0.0, ""
			p.streams[s.Stream].cancel()
			delete(p.streams, s.Stream)
		}
	case "quiet":
		err = p.quiet(time.Duration(s.MS) * time.Millisecond)
	case "close":
		p.streams[s.Stream].cancel()
		delete(p.streams, s.Stream)
	}
	if result == nil || err != nil {
		return nil, err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	var settled map[string]any
	err = json.Unmarshal([]byte(strings.ReplaceAll(string(data), p.prefix, runToken)), &settled)
	return settled, err
}

// expand puts the run's prefix into everything the step sends.
func (p *goldenPlayer) expand(s goldenStep) (goldenStep, error) {
	s.Node, s.Go = nil, nil
	data, err := json.Marshal(s)
	if err != nil {
		return s, err
	}
	var out goldenStep
	err = json.Unmarshal([]byte(strings.ReplaceAll(string(data), runToken, p.prefix)), &out)
	return out, err
}

func (p *goldenPlayer) exec(sql string, args ...any) error {
	_, err := p.admin.Exec(context.Background(), sql, args...)
	return err
}

func (p *goldenPlayer) announce(namespace, environment string) error {
	payload, err := json.Marshal(map[string]string{"namespace": namespace, "environment": environment})
	if err != nil {
		return err
	}
	return p.exec(`SELECT pg_notify('config_changed', $1)`, string(payload))
}

const deleteRow = `DELETE FROM config.config_values WHERE namespace = $1 AND key = $2 AND environment = $3 AND COALESCE(user_id, '') = $4`

// sql replaces the rows: an UPDATE would let the audit trigger overwrite updated_at.
func (p *goldenPlayer) sql(s goldenStep) error {
	p.stale = true
	touched := map[[2]string]bool{}
	for _, r := range s.Rows {
		if err := p.exec(deleteRow, r.Namespace, r.Key, r.Environment, r.UserID); err != nil {
			return err
		}
		err := p.exec(`INSERT INTO config.config_values
			(namespace, key, environment, user_id, value_type, value_data, is_secret, value_encrypted, description, default_value, consuming_service, updated_at)
			VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9, $10, $11, $12::text::timestamptz)`,
			r.Namespace, r.Key, r.Environment, r.UserID, r.ValueType, r.Data, r.Secret, r.Blob, r.Description, r.DefaultValue, r.ConsumingService, r.UpdatedAt)
		if err != nil {
			return err
		}
		touched[[2]string{r.Namespace, r.Environment}] = true
	}
	if s.Notify == nil {
		for scope := range touched {
			if err := p.announce(scope[0], scope[1]); err != nil {
				return err
			}
		}
		return nil
	}
	for _, payload := range *s.Notify {
		if err := p.exec(`SELECT pg_notify('config_changed', $1)`, payload); err != nil {
			return err
		}
	}
	return nil
}

// storeAnyway writes the value that Node accepted and Go refuses: the steps that follow read it.
func (p *goldenPlayer) storeAnyway(s goldenStep) error {
	var text string
	for _, v := range s.Request["value"].(map[string]any) {
		text = fmt.Sprint(v)
	}
	namespace := s.Request["namespace"].(string)
	err := p.exec(`UPDATE config.config_values SET value_data = $1, updated_at = NOW()
		WHERE namespace = $2 AND key = $3 AND environment = 'staging' AND user_id IS NULL`, text, namespace, s.Request["key"])
	if err != nil {
		return err
	}
	return p.announce(namespace, "staging")
}

// settled waits until the service has handled every notification sent so far. It handles them in
// order, so a later write it already serves proves it.
func (p *goldenPlayer) settled() error {
	if !p.stale {
		return nil
	}
	p.mark++
	want := strconv.Itoa(p.mark)
	namespace := p.prefix + "-settled"
	if err := p.exec(deleteRow, namespace, "mark", "staging", ""); err != nil {
		return err
	}
	if err := p.exec(`INSERT INTO config.config_values (namespace, key, environment, value_data) VALUES ($1, 'mark', 'staging', $2)`, namespace, want); err != nil {
		return err
	}
	if err := p.announce(namespace, "staging"); err != nil {
		return err
	}
	client := configv1.NewConfigServiceClient(p.connect())
	for deadline := time.Now().Add(guard); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		got, err := client.GetConfig(context.Background(), &configv1.GetConfigRequest{Namespace: namespace})
		if err != nil {
			return err
		}
		if got.GetValues()["mark"].GetStringVal() == want {
			p.stale = false
			return nil
		}
	}
	return errors.New("the service did not handle the notifications in time")
}

func (s goldenStep) outgoing(ctx context.Context) context.Context {
	for _, header := range s.Metadata {
		ctx = metadata.AppendToOutgoingContext(ctx, header[0], header[1])
	}
	return ctx
}

// encode fills req from the step and returns the codec that appends its raw bytes.
func (s goldenStep) encode(req proto.Message) (grpc.CallOption, error) {
	data, err := json.Marshal(s.Request)
	if err != nil {
		return nil, err
	}
	raw, err := hex.DecodeString(s.Raw)
	if err != nil {
		return nil, err
	}
	return grpc.ForceCodec(appendCodec{raw}), protojson.Unmarshal(data, req)
}

func tree(m proto.Message) map[string]any {
	data, err := protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}.Marshal(m)
	if err != nil {
		panic(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return out
}

func (p *goldenPlayer) call(s goldenStep) (map[string]any, error) {
	if err := p.settled(); err != nil {
		return nil, err
	}
	var req, resp proto.Message
	switch s.RPC {
	case "GetConfig":
		req, resp = &configv1.GetConfigRequest{}, &configv1.ConfigSnapshot{}
	case "SetConfig":
		req, resp = &configv1.SetConfigRequest{}, &configv1.SetConfigResponse{}
		p.stale = true
	case "ListKeys":
		req, resp = &configv1.ListKeysRequest{}, &configv1.ListKeysResponse{}
	case "GetSecret":
		req, resp = &configv1.GetSecretRequest{}, &configv1.GetSecretResponse{}
	}
	codec, err := s.encode(req)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(s.outgoing(context.Background()), guard)
	defer cancel()
	err = p.connect(s.SANs...).Invoke(ctx, servicePath+s.RPC, req, resp, codec)
	st := status.Convert(err)
	// protobuf-go varies the white space of its messages from build to build.
	text := strings.ReplaceAll(st.Message(), "\u00a0", " ")
	result := map[string]any{"code": float64(st.Code()), "message": text, "response": nil}
	if err == nil {
		response := tree(resp)
		if err := p.symbols.settle(s, response); err != nil {
			return nil, err
		}
		result["response"] = response
	}
	return result, nil
}

func (p *goldenPlayer) open(s goldenStep) error {
	if err := p.settled(); err != nil {
		return err
	}
	req := &configv1.WatchConfigRequest{}
	codec, err := s.encode(req)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(s.outgoing(context.Background()), time.Duration(s.DeadlineMS)*time.Millisecond)
	recv, err := configv1.NewConfigServiceClient(p.connect(s.SANs...)).WatchConfig(ctx, req, codec)
	if err != nil {
		cancel()
		return err
	}
	stream := &goldenStream{s, cancel, make(chan *configv1.ConfigSnapshot, 1000), make(chan error, 1)}
	p.streams[s.Stream] = stream
	go func() {
		for {
			message, err := recv.Recv()
			if err != nil {
				stream.ended <- err
				return
			}
			stream.messages <- message
		}
	}()
	return nil
}

func (p *goldenPlayer) await(s goldenStep) (map[string]any, error) {
	stream := p.streams[s.Stream]
	messages := []any{}
	expired := time.After(time.Duration(stream.step.DeadlineMS)*time.Millisecond + guard)
	for len(messages) < s.N {
		select {
		case message := <-stream.messages:
			settled := tree(message)
			if err := p.symbols.settle(stream.step, settled); err != nil {
				return nil, err
			}
			messages = append(messages, settled)
		case err := <-stream.ended:
			return nil, fmt.Errorf("the stream ended after %d of %d messages: %w", len(messages), s.N, err)
		case <-expired:
			return nil, fmt.Errorf("%d of %d messages arrived", len(messages), s.N)
		}
	}
	result := map[string]any{"messages": messages}
	if s.Ending {
		select {
		case message := <-stream.messages:
			return nil, fmt.Errorf("a message instead of the ending: %v", message)
		case err := <-stream.ended:
			st := status.Convert(err)
			result["code"], result["message"] = float64(st.Code()), st.Message()
		case <-expired:
			return nil, errors.New("the stream did not end")
		}
		stream.cancel()
		delete(p.streams, s.Stream)
	}
	return result, nil
}

// quiet fails on anything that arrives on an open stream within d.
func (p *goldenPlayer) quiet(d time.Duration) error {
	time.Sleep(d)
	for name, stream := range p.streams {
		select {
		case message := <-stream.messages:
			return fmt.Errorf("an extra message arrived on %s: %v", name, message)
		case err := <-stream.ended:
			return fmt.Errorf("%s ended: %w", name, err)
		default:
		}
	}
	return nil
}

// restore registers the clean-up: the run's own rows go, the named rows return as they are now.
func (p *goldenPlayer) restore(t *testing.T, rows []goldenScope) {
	t.Helper()
	must := func(err error) {
		if err != nil {
			t.Error(err)
		}
	}
	for _, r := range rows {
		var saved []byte
		err := p.admin.QueryRow(context.Background(), `SELECT to_jsonb(v) FROM config.config_values v
			WHERE namespace = $1 AND key = $2 AND environment = $3 AND COALESCE(user_id, '') = $4`, r.Namespace, r.Key, r.Environment, r.UserID).Scan(&saved)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			must(p.exec(deleteRow, r.Namespace, r.Key, r.Environment, r.UserID))
			if saved != nil {
				must(p.exec(`INSERT INTO config.config_values SELECT * FROM jsonb_populate_record(NULL::config.config_values, $1)`, saved))
			}
			must(p.announce(r.Namespace, r.Environment))
		})
	}
	t.Cleanup(func() { must(p.exec(`DELETE FROM config.config_values WHERE namespace LIKE $1`, p.prefix+"%")) })
}

func TestGoldenReplay(t *testing.T) { // AC-4, AC-23
	for _, name := range []string{"read", "write", "secret", "listkeys", "watch", "letters"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(goldenDir, name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			tr, err := parseTranscript(data)
			if err != nil {
				t.Fatal(err)
			}
			r := newDBRig(t, feed.Options{DisableTick: true})
			p := newGoldenPlayer(r.admin, func(sans ...string) *grpc.ClientConn { return connect(t, r.lis, r.ca, sans...) })
			p.restore(t, tr.Teardown)
			for _, s := range tr.Steps {
				got, err := p.play(s)
				if err == nil && s.Node != nil {
					err = compareResult(s, got)
				}
				if err != nil {
					t.Errorf("step %s: %v", s.ID, err)
					if got == nil {
						t.FailNow()
					}
				}
			}
		})
	}
}

package wire

import (
	"encoding/hex"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
)

func unhex(t *testing.T, s string, into proto.Message) {
	t.Helper()
	raw, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}

// AC-14: the text that reaches users.metadata, from the request's own bytes.
func TestStructJSON_MatchesTheRecordedText(t *testing.T) {
	eachVector(t, "struct_json", func(t *testing.T, v wireVector) {
		req := &identityv1.UpdateUserMetadataRequest{}
		unhex(t, v.RequestHex, req)
		if got := StructJSON(req.GetMetadata()); got != v.JSON {
			t.Errorf("StructJSON = %s\nwant         %s", got, v.JSON)
		}
	})
	if got := StructJSON(nil); got != "{}" {
		t.Errorf("StructJSON(nil) = %s", got)
	}
	unset := &structpb.Struct{Fields: map[string]*structpb.Value{"a": {}, "b": structpb.NewBoolValue(true)}}
	if got := StructJSON(unset); got != `{"b":true}` {
		t.Errorf("a value without a kind: %s", got)
	}
}

func TestMetadataStruct_MatchesTheRecordedReply(t *testing.T) {
	eachVector(t, "metadata_struct", func(t *testing.T, v wireVector) {
		want := &identityv1.GetUserMetadataResponse{}
		unhex(t, v.ResponseHex, want)
		var raw []byte
		if v.Stored != nil {
			raw = []byte(*v.Stored)
		}
		if got := MetadataStruct(raw); !proto.Equal(got, want.GetUserMetadata().GetMetadata()) {
			t.Errorf("MetadataStruct(%s) = %v, want %v", raw, got, want.GetUserMetadata().GetMetadata())
		}
	})
	for _, notAnObject := range []string{`[1,2]`, `"text"`, `5`, `true`} {
		if got := MetadataStruct([]byte(notAnObject)); got == nil || len(got.Fields) != 0 {
			t.Errorf("MetadataStruct(%s) = %v, want an empty struct", notAnObject, got)
		}
	}
	if got := MetadataStruct([]byte(`{"n":1e999}`)).Fields["n"].GetKind(); got == nil {
		t.Error("a number beyond float64 has no kind")
	} else if _, isNull := got.(*structpb.Value_NullValue); !isNull {
		t.Errorf("a number beyond float64 reads as %T, want null", got)
	}
}

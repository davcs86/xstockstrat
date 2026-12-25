package event_test

import (
	"encoding/hex"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/event"
)

type jsonVector struct{ name, wire, want string }

// wire is an AppendEventRequest encoded by the Node service's codec; want is its JSON.stringify of the
// decoded field. Keys are in sorted order: object key order is the one thing StructJSON does not reproduce.
var payloadVectors = []jsonVector{
	{"empty", "2a00", "{}"},
	{"scalars", "2a350a080a016112031a01730a0e0a0162120911000000000000f03f0a070a0163120220010a070a0164120220000a070a016512020800", "{\"a\":\"s\",\"b\":1,\"c\":true,\"d\":false,\"e\":null}"},
	{"nested", "2a500a450a016112402a3e0a3c0a016212372a350a330a0163122e322c0a0911000000000000f03f0a1b32190a091100000000000000400a0c2a0a0a080a016412031a01780a0208000a070a017a12023200", "{\"a\":{\"b\":{\"c\":[1,[2,{\"d\":\"x\"}],null]}},\"z\":[]}"},
	{"nonfinite", "2a640a100a03696e66120911000000000000f07f0a2b0a046c697374122332210a0911000000000000f87f0a0911000000000000f07f0a0911000000000000f0ff0a100a036e616e120911000000000000f87f0a110a046e696e66120911000000000000f0ff", "{\"inf\":null,\"list\":[null,null,null],\"nan\":null,\"ninf\":null}"},
	{"negzero", "2a270a150a046c697374120d320b0a091100000000000000800a0e0a017a1209110000000000000080", "{\"list\":[0],\"z\":0}"},
	{"unsetKind", "2a2b0a0e0a0162120911000000000000f03f0a190a046c6973741211320f0a000a0911000000000000f03f0a00", "{\"b\":1,\"list\":[null,1,null]}"},
	{"numbers", "2a90020a0e0a016112091150efe2d6e41a4b440a0e0a016212091148afbc9af2d77a3e0a0e0a0163120911dabc047e3ac51a440a0e0a0164120911343333333333d33f0a0e0a016512091101000000000000000a0e0a0166120911ffffffffffffef7f0a0e0a016712091148afbc9af2d77abe0a0e0a0168120911408cb5781daf15440a0e0a01691209118dedb5a0f7c6b03e0a0e0a016a120911000000000000f83f0a0e0a016b12091100000000000045c00a0e0a016c12091100000000000040430a0e0a016d12091100000000000059400a0e0a016e1209119c7500883ce4377e0a0e0a016f120911000000000000f03f0a0e0a01701209114fefe2d6e41a4b440a0e0a017112091171d2bf1a23b6b43e", "{\"a\":1e+21,\"b\":1e-7,\"c\":123456789012345680000,\"d\":0.30000000000000004,\"e\":5e-324,\"f\":1.7976931348623157e+308,\"g\":-1e-7,\"h\":100000000000000000000,\"i\":0.000001,\"j\":1.5,\"k\":-42,\"l\":9007199254740992,\"m\":100,\"n\":1e+300,\"o\":1,\"p\":999999999999999900000,\"q\":0.0000012345}"},
	{"strings", "2a5f0a1a0a016112151a1371756f746522206261636b5c20736c6173682f0a100a0162120b1a09080c0a0d0900011f7f0a110a0163120c1a0a3c3e2627e280a8e280a90a130a0164120e1a0cc3a9f09f9880ed9fbfee80800a070a016512021a00", "{\"a\":\"quote\\\" back\\\\ slash/\",\"b\":\"\\b\\f\\n\\r\\t\\u0000\\u0001\\u001f\u007f\",\"c\":\"<>&'\u2028\u2029\",\"d\":\"\u00e9\U0001f600\ud7ff\ue000\",\"e\":\"\"}"},
	{"keyEscapes", "2a120a100a036b220a120911000000000000f03f", "{\"k\\\"\\n\":1}"},
}

var metadataVectors = []jsonVector{
	{"one", "32060a016b120176", "{\"k\":\"v\"}"},
	{"escapes", "32060a0161120131320d0a016212082271220a3ce280a8", "{\"a\":\"1\",\"b\":\"\\\"q\\\"\\n<\u2028\"}"},
}

func decodeRequest(t *testing.T, wire string) *ledgerv1.AppendEventRequest {
	t.Helper()
	raw, err := hex.DecodeString(wire)
	if err != nil {
		t.Fatalf("vector is not hex: %v", err)
	}
	req := &ledgerv1.AppendEventRequest{}
	if err := proto.Unmarshal(raw, req); err != nil {
		t.Fatalf("vector does not decode: %v", err)
	}
	return req
}

func TestStructJSON_MatchesJSONStringify(t *testing.T) {
	for _, v := range payloadVectors {
		if got := event.StructJSON(decodeRequest(t, v.wire).GetPayload()); got != v.want {
			t.Errorf("%s:\n got %q\nwant %q", v.name, got, v.want)
		}
	}
}

func TestStructJSON_AbsentPayloadIsAnEmptyObject(t *testing.T) {
	if got := event.StructJSON(decodeRequest(t, "").GetPayload()); got != "{}" {
		t.Errorf("StructJSON(nil) = %q, want {}", got)
	}
	if got := event.StructJSON(&structpb.Struct{}); got != "{}" {
		t.Errorf("StructJSON(empty) = %q, want {}", got)
	}
}

func TestStructJSON_UnsetKindIsDroppedInObjectsAndNullInLists(t *testing.T) {
	list := structpb.NewListValue(&structpb.ListValue{Values: []*structpb.Value{nil, {}, structpb.NewBoolValue(true)}})
	in := &structpb.Struct{Fields: map[string]*structpb.Value{
		"dropped": {},
		"nil":     nil,
		"list":    list,
		"empty":   {Kind: &structpb.Value_StructValue{}},
		"none":    {Kind: &structpb.Value_ListValue{}},
	}}
	if got, want := event.StructJSON(in), `{"empty":{},"list":[null,null,true],"none":[]}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestStructJSON_WritesKeysInSortedOrder(t *testing.T) {
	in, err := structpb.NewStruct(map[string]any{"b": 1, "10": 2, "9": 3, "a": map[string]any{"z": 1, "y": 2}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := event.StructJSON(in), `{"10":2,"9":3,"a":{"y":2,"z":1},"b":1}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestMetadataJSON_MatchesJSONStringify(t *testing.T) {
	for _, v := range metadataVectors {
		if got := event.MetadataJSON(decodeRequest(t, v.wire).GetMetadata()); got != v.want {
			t.Errorf("%s:\n got %q\nwant %q", v.name, got, v.want)
		}
	}
}

func TestMetadataJSON_AbsentIsAnEmptyObjectAndKeysAreSorted(t *testing.T) {
	if got := event.MetadataJSON(decodeRequest(t, "").GetMetadata()); got != "{}" {
		t.Errorf("MetadataJSON(nil) = %q, want {}", got)
	}
	if got, want := event.MetadataJSON(map[string]string{"b": "1", "a": "2"}), `{"a":"2","b":"1"}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

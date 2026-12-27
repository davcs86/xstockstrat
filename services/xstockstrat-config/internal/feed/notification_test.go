package feed

import "testing"

func TestDecodeNotification(t *testing.T) {
	for payload, want := range map[string][3]any{
		`{"namespace":"acme","key":"k","environment":"production","user_id":null}`: {"acme", "production", true},
		`{"namespace":"acme"}`:                     {"acme", "staging", true},
		`{"namespace":"acme","environment":null}`:  {"acme", "staging", true},
		`{"namespace":"acme","environment":""}`:    {"acme", "", true},
		`{"namespace":"acme","environment":"dev"}`: {"acme", "dev", true},
		`{"namespace":"acme","environment":5}`:     {"acme", "", true},
		` {"namespace":"a","namespace":"b"} `:      {"b", "staging", true},
		`{"Namespace":"acme"}`:                     {"", "", false},
		`{"namespace":""}`:                         {"", "", false},
		`{"namespace":5}`:                          {"", "", false},
		`{"namespace":null}`:                       {"", "", false},
		`{"marker":"relative_keys_v1"}`:            {"", "", false},
		`{}`:                                       {"", "", false}, `null`: {"", "", false}, `[]`: {"", "", false}, `5`: {"", "", false}, `"acme"`: {"", "", false},
		`not json`: {"", "", false}, `{"namespace":"acme"`: {"", "", false}, ``: {"", "", false},
	} {
		namespace, environment, ok := decodeNotification(payload)
		if got := [3]any{namespace, environment, ok}; got != want {
			t.Errorf("%s: %v, want %v", payload, got, want)
		}
	}
}

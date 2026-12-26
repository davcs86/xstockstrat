package service

import (
	"encoding/json"
	"strconv"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/alert"
	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/repository"
)

// alertOf leaves the context out: only GetAlert returns it.
func alertOf(row *repository.Alert) *notifyv1.Alert {
	a := &notifyv1.Alert{
		AlertId:       row.ID,
		Severity:      alert.NormalizeSeverity(notifyv1.AlertSeverity(row.Severity)),
		Category:      row.Category,
		Title:         row.Title,
		Body:          row.Body,
		SourceService: row.SourceService,
		TargetUserId:  row.TargetUserID,
		CreatedAt:     timestamppb.New(row.CreatedAt),
		Tags:          row.Tags,
		Acknowledged:  row.Acknowledged,
		CorrelationId: row.CorrelationID,
		Read:          row.ReadAt != nil,
	}
	if row.ReadAt != nil {
		a.ReadAt = timestamppb.New(*row.ReadAt)
	}
	return a
}

// contextOf reads a stored context; JSON null is an empty one. A number beyond float64 becomes infinite,
// which protojson would refuse.
func contextOf(text string) (*structpb.Struct, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	if s := valueOf(raw).GetStructValue(); s != nil {
		return jscompat.CleanStruct(s), nil
	}
	return &structpb.Struct{}, nil
}

func valueOf(raw any) *structpb.Value {
	switch v := raw.(type) {
	case bool:
		return structpb.NewBoolValue(v)
	case string:
		return structpb.NewStringValue(v)
	case json.Number:
		// The only possible error is a value out of range, returned as an infinity.
		f, _ := strconv.ParseFloat(v.String(), 64)
		return structpb.NewNumberValue(f)
	case []any:
		list := &structpb.ListValue{Values: make([]*structpb.Value, 0, len(v))}
		for _, element := range v {
			list.Values = append(list.Values, valueOf(element))
		}
		return structpb.NewListValue(list)
	case map[string]any:
		s := &structpb.Struct{Fields: make(map[string]*structpb.Value, len(v))}
		for key, value := range v {
			s.Fields[key] = valueOf(value)
		}
		return structpb.NewStructValue(s)
	}
	return structpb.NewNullValue()
}

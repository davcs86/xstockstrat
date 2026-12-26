// Package alert holds what every part of notify must agree on about an alert's severity.
package alert

import notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"

// Unrecognized is what the Node service made of every severity outside the enum: it was stored, streamed
// and matched as this one value.
const Unrecognized notifyv1.AlertSeverity = -1

func NormalizeSeverity(s notifyv1.AlertSeverity) notifyv1.AlertSeverity {
	if _, known := notifyv1.AlertSeverity_name[int32(s)]; known {
		return s
	}
	return Unrecognized
}

// SeverityName is the name in logs, Slack text and email. String() would render an unknown value as a number.
func SeverityName(s notifyv1.AlertSeverity) string {
	if name, known := notifyv1.AlertSeverity_name[int32(s)]; known {
		return name
	}
	return "UNRECOGNIZED"
}

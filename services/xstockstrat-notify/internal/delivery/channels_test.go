package delivery

import (
	"testing"

	"github.com/xstockstrat/notify/internal/email"
)

func TestDescribeChannels(t *testing.T) {
	for _, c := range []struct {
		slack, key        string
		route             email.Route
		push              bool
		enabled, disabled string
	}{
		{"", "", email.RouteRerouteLost, false, "", "slack,sendgrid,commsgun,push"},
		{slackURL, apiKey, email.RouteAttempt, true, "slack,sendgrid,commsgun,push", ""},
		{slackURL, "", email.RouteHold, true, "slack,push", "sendgrid,commsgun"},
		{" \n", "\u00A0", email.RouteHold, false, "", "slack,sendgrid,commsgun,push"},
		{"\u00A0" + slackURL + "\uFEFF", "", email.RouteHold, false, "slack", "sendgrid,commsgun,push"},
		{"", "", email.RouteRerouteDeliberate, false, "", "slack,sendgrid,commsgun,push"},
	} {
		r := newRig(nil, nil, c.slack, c.key)
		r.queue.route = c.route
		if on, off := DescribeChannels(r.fanout, c.push); on != c.enabled || off != c.disabled {
			t.Errorf("%+v: %q / %q", c, on, off)
		}
	}
}

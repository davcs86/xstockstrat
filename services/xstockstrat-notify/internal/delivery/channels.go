package delivery

import (
	"strings"

	"github.com/xstockstrat/notify/internal/email"
)

// DescribeChannels lists channel names for the startup line, never a URL, a key or an address. commsgun
// counts as enabled when a worker tick would attempt a delivery right now.
func DescribeChannels(f *Fanout, pushEnabled bool) (enabled, disabled string) {
	var on, off []string
	for _, c := range []struct {
		name string
		on   bool
	}{
		{"slack", f.slack.configured},
		{"sendgrid", f.sendgrid.HasCredential()},
		{"commsgun", f.commsgun.Route() == email.RouteAttempt},
		{"push", pushEnabled},
	} {
		if c.on {
			on = append(on, c.name)
		} else {
			off = append(off, c.name)
		}
	}
	return strings.Join(on, ","), strings.Join(off, ",")
}

package webpush

import (
	"errors"
	"net/netip"
	"strings"

	"github.com/xstockstrat/notify/internal/urlrule"
)

// ErrEndpoint marks an endpoint that no push service issues.
var ErrEndpoint = errors.New("invalid endpoint")

// rewritten holds the characters the library's URL parser would have changed on the way out.
const rewritten = "{}|\\^`<>\"' \r\n\t"

// CheckEndpoint accepts only an endpoint whose text is already its normalized form, so that what is
// signed, dialed and requested cannot differ from what the browser registered. The host must be a name
// on port 443; what the name resolves to is checked by the transport.
func CheckEndpoint(raw string) (urlrule.URL, error) {
	u, reason := urlrule.CheckHTTPS(raw)
	_, notAddress := netip.ParseAddr(strings.Trim(u.Host, "[]"))
	if reason != "" || u.Href != raw || strings.ContainsAny(raw, rewritten) || u.Port != "443" || notAddress == nil {
		return urlrule.URL{}, ErrEndpoint
	}
	return u, nil
}

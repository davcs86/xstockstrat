package webpush

import (
	"errors"
	"strings"

	"github.com/xstockstrat/notify/internal/urlrule"
)

// ErrEndpoint marks a stored endpoint that no push service issues.
var ErrEndpoint = errors.New("invalid endpoint")

// rewritten holds the characters the library's URL parser would have changed on the way out.
const rewritten = "{}|\\^`<>\"' \r\n\t"

// CheckEndpoint accepts only an endpoint whose text is already its normalized form, so that what is
// signed, dialed and requested cannot differ from what the browser registered.
func CheckEndpoint(raw string) (urlrule.URL, error) {
	u, ok := urlrule.Parse(raw)
	if !ok || u.Scheme != "https" || u.Credentials || u.Href != raw || strings.ContainsAny(raw, rewritten) {
		return urlrule.URL{}, ErrEndpoint
	}
	return u, nil
}

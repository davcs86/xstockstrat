// Package urlrule decides which URLs notify may POST to. Parsing is WHATWG, like the browsers' and
// Node's: net/url disagrees on host case, IDN, backslashes and numeric hosts, and any disagreement
// between the parser that checks and the one that dials is an SSRF hole.
package urlrule

import (
	"strings"

	whatwg "github.com/nationallibraryofnorway/whatwg-url/url"

	"github.com/xstockstrat/notify/internal/jscompat"
)

const (
	maxURLLength = 2048
	defaultPort  = "443"
	httpsPrefix  = "https://"
)

// Reason is why a URL was refused. A callback URL is a capability: it never appears in a reason.
type Reason string

const (
	TooLong          Reason = "too_long"
	BadCharacters    Reason = "bad_characters"
	Unparseable      Reason = "unparseable"
	Scheme           Reason = "scheme"
	Userinfo         Reason = "userinfo"
	TrailingDot      Reason = "trailing_dot"
	OriginNotAllowed Reason = "origin_not_allowed"
)

// URL holds the parsed parts a request is built from, so that nothing parses the text a second time.
type URL struct {
	Scheme string // without the colon
	Host   string // host name or bracketed IPv6 address
	Port   string // explicit or the scheme's default
	Target string // request target: path and query as serialized
	Href   string
	// Credentials is true when the URL carries a user name or password.
	Credentials bool

	parsed *whatwg.Url
}

// Authority is host:port, the form the allowlist and the logs use.
func (u URL) Authority() string { return u.Host + ":" + u.Port }

// Parse accepts any absolute http or https URL. Errors are not reported: their text quotes the input.
func Parse(raw string) (URL, bool) {
	parsed, err := whatwg.Parse(raw)
	if err != nil {
		return URL{}, false
	}
	return fromParsed(parsed)
}

// IsURL reports whether raw parses as an absolute URL of any scheme.
func IsURL(raw string) bool {
	_, err := whatwg.Parse(raw)
	return err == nil
}

// Resolve resolves a redirect's Location against u.
func (u URL) Resolve(ref string) (URL, bool) {
	parsed, err := u.parsed.Parse(ref)
	if err != nil {
		return URL{}, false
	}
	return fromParsed(parsed)
}

func fromParsed(parsed *whatwg.Url) (URL, bool) {
	scheme := strings.TrimSuffix(parsed.Protocol(), ":")
	port := parsed.Port()
	switch {
	case port != "":
	case scheme == "https":
		port = defaultPort
	case scheme == "http":
		port = "80"
	}
	u := URL{
		Scheme: scheme, Host: parsed.Hostname(), Port: port, Href: parsed.Href(false),
		Credentials: parsed.Username() != "" || parsed.Password() != "",
		parsed:      parsed,
	}
	if scheme != "https" && scheme != "http" {
		return u, false
	}
	// Cut from the serialization: Search() drops the "?" of an empty query, which Node sends.
	_, afterScheme, _ := strings.Cut(parsed.Href(true), "//")
	if slash := strings.IndexByte(afterScheme, '/'); slash >= 0 {
		u.Target = afterScheme[slash:]
	}
	return u, true
}

func hasWhitespaceOrControl(raw string) bool {
	return strings.ContainsFunc(raw, func(r rune) bool { return r <= ' ' || r == 0x7f })
}

// CheckHTTPS is the rule without the allowlist; the commsgun enqueue URL must pass it too.
func CheckHTTPS(raw string) (URL, Reason) {
	if jscompat.UTF16Len(raw) > maxURLLength {
		return URL{}, TooLong
	}
	// Before parsing: the parser strips tabs and newlines and trims surrounding controls and spaces.
	if hasWhitespaceOrControl(raw) {
		return URL{}, BadCharacters
	}
	u, ok := Parse(raw)
	switch {
	case !ok && u.Scheme == "":
		return URL{}, Unparseable
	case u.Scheme != "https":
		return URL{}, Scheme
	case u.Credentials:
		return URL{}, Userinfo
	case strings.HasSuffix(u.Host, "."):
		return URL{}, TrailingDot
	}
	return u, ""
}

// ParseAllowedOrigins reads the comma-separated allowlist; a malformed entry matches nothing.
func ParseAllowedOrigins(raw string) (origins map[string]bool, malformed int) {
	origins = map[string]bool{}
	if jscompat.TrimSpace(raw) == "" {
		return origins, 0
	}
	for part := range strings.SplitSeq(raw, ",") {
		host := strings.TrimPrefix(jscompat.TrimSpace(part), httpsPrefix)
		if host == "" || hasWhitespaceOrControl(host) || strings.ContainsAny(host, `?#\`) {
			malformed++
			continue
		}
		u, ok := Parse(httpsPrefix + host)
		if !ok || u.Credentials || u.Target != "/" {
			malformed++
			continue
		}
		origins[u.Authority()] = true
	}
	return origins, malformed
}

// Check is the whole rule: exact equality of host and port with one allowlist entry, because any
// prefix, suffix or substring comparison here reopens SSRF.
func Check(raw, allowedOrigins string) (URL, Reason) {
	u, reason := CheckHTTPS(raw)
	if reason != "" {
		return URL{}, reason
	}
	if origins, _ := ParseAllowedOrigins(allowedOrigins); !origins[u.Authority()] {
		return URL{}, OriginNotAllowed
	}
	return u, ""
}

// DisplayOrigin names a stored URL that no longer passes the rule: host and port, never path or query.
func DisplayOrigin(raw string) string {
	parsed, err := whatwg.Parse(raw)
	if err != nil {
		return "unparseable origin"
	}
	port := parsed.Port()
	if port == "" {
		port = defaultPort
	}
	return parsed.Hostname() + ":" + port
}

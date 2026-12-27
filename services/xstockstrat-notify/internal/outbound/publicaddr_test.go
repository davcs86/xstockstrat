package outbound

import (
	"errors"
	"testing"
)

// Feature 408 AC-2.
func TestRefuseNonPublic(t *testing.T) {
	for address, public := range map[string]bool{
		"142.250.1.188:443":             true,
		"100.63.255.255:443":            true,
		"100.128.0.0:443":               true,
		"172.32.0.1:443":                true,
		"223.255.255.255:443":           true,
		"[2607:f8b0:4004::bc]:443":      true,
		"[2a01:111:f100::1]:443":        true,
		"[::ffff:142.250.1.188]:443":    true,
		"0.0.0.0:443":                   false,
		"10.0.0.5:443":                  false,
		"100.64.0.1:443":                false,
		"100.127.255.255:443":           false,
		"127.0.0.1:443":                 false,
		"169.254.169.254:443":           false,
		"172.16.0.1:443":                false,
		"172.31.255.255:443":            false,
		"192.0.0.170:443":               false,
		"192.0.2.1:443":                 false,
		"192.88.99.1:443":               false,
		"192.168.1.1:443":               false,
		"198.18.0.1:443":                false,
		"198.51.100.1:443":              false,
		"203.0.113.1:443":               false,
		"224.0.0.1:443":                 false,
		"240.0.0.1:443":                 false,
		"255.255.255.255:443":           false,
		"[::]:443":                      false,
		"[::1]:443":                     false,
		"[::ffff:10.0.0.5]:443":         false,
		"[::10.0.0.5]:443":              false,
		"[64:ff9b::a00:5]:443":          false,
		"[64:ff9b:1::1]:443":            false,
		"[100::1]:443":                  false,
		"[2001::1]:443":                 false,
		"[2001:db8::1]:443":             false,
		"[2002:a00:5::1]:443":           false,
		"[3fff::1]:443":                 false,
		"[fc00::1]:443":                 false,
		"[fd7a:115c:a1e0::1]:443":       false,
		"[fe80::1%eth0]:443":            false,
		"[2607:f8b0:4004::bc%eth0]:443": true,
		"[ff02::1]:443":                 false,
		"push.example:443":              false,
		"10.0.0.5":                      false,
		"":                              false,
	} {
		err := refuseNonPublic("tcp", address, nil)
		if (err == nil) != public || err != nil && !errors.Is(err, errNotPublic) {
			t.Errorf("%s: %v, want public=%v", address, err, public)
		}
	}
}

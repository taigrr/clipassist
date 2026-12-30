package ipaddr

import "testing"

func TestClassifyAddressBoundaries(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"9.255.255.255", "IPv4 — Public"},
		{"10.0.0.0", "IPv4 — Private"},
		{"10.255.255.255", "IPv4 — Private"},
		{"11.0.0.0", "IPv4 — Public"},
		{"172.15.255.255", "IPv4 — Public"},
		{"172.16.0.0", "IPv4 — Private"},
		{"172.31.255.255", "IPv4 — Private"},
		{"172.32.0.0", "IPv4 — Public"},
		{"192.167.255.255", "IPv4 — Public"},
		{"192.168.0.0", "IPv4 — Private"},
		{"192.168.255.255", "IPv4 — Private"},
		{"192.169.0.0", "IPv4 — Public"},
		{"127.0.0.0", "IPv4 — Loopback"},
		{"127.255.255.255", "IPv4 — Loopback"},
		{"169.254.0.0", "IPv4 — Link-Local"},
		{"169.254.255.255", "IPv4 — Link-Local"},
		{"0.0.0.0", "IPv4 — Unspecified"},
		{"224.0.0.0", "IPv4 — Multicast"},
		{"239.255.255.255", "IPv4 — Multicast"},
		{"::", "IPv6 — Unspecified"},
		{"0:0:0:0:0:0:0:1", "IPv6 — Loopback"},
		{"fc00::", "IPv6 — Private"},
		{"fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "IPv6 — Private"},
		{"fe80::", "IPv6 — Link-Local"},
		{"febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "IPv6 — Link-Local"},
		{"fec0::1", "IPv6 — Public"},
		{"ff02::1", "IPv6 — Multicast"},
		{"2001:db8::1", "IPv6 — Public"},
		{"::ffff:127.0.0.1", "IPv4 — Loopback"},
		{"::ffff:192.168.1.1", "IPv4 — Private"},
		{"::ffff:169.254.1.1", "IPv4 — Link-Local"},
		{"::ffff:224.0.0.1", "IPv4 — Multicast"},
		{"::ffff:0.0.0.0", "IPv4 — Unspecified"},
		{"::ffff:8.8.8.8", "IPv4 — Public"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := Classify(tt.input); got != tt.want {
				t.Errorf("Classify(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestClassifyRejectsNonAddresses(t *testing.T) {
	for _, input := range []string{
		"", "localhost", "256.0.0.1", "192.168.001.1", "1.2.3",
		" 127.0.0.1", "127.0.0.1\n", "127.0.0.1:80", "192.168.1.0/24",
		"[::1]", "[::1]:80", "fe80::1%eth0", "2001:db8::/32", "1::2::3",
	} {
		t.Run(input, func(t *testing.T) {
			if got := Classify(input); got != "" {
				t.Errorf("Classify(%q) = %q, want no classification", input, got)
			}
		})
	}
}

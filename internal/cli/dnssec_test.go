package cli

import "testing"

func TestDNSSECCommands(t *testing.T) {
	for _, tc := range []struct {
		args []string
		path string
		body map[string]any
	}{
		{[]string{"dns", "dnssec", "enable", "example.com"}, "/domain/enablednssec", map[string]any{"domainname": "example.com"}},
		{[]string{"dns", "dnssec", "disable", "example.com", "--yes"}, "/domain/disablednssec", map[string]any{"domainname": "example.com"}},
		{[]string{"dns", "dnssec", "add", "example.com", "--dnskey", "AwEAAQ==", "--flags", "257", "--algorithm", "13"}, "/domain/adddnssecrecord", map[string]any{"domainname": "example.com", "dnskey": "AwEAAQ==", "flags": float64(257), "algorithm": float64(13)}},
		{[]string{"dns", "dnssec", "delete", "k1", "--yes"}, "/domain/deletednssecrecord", map[string]any{"recordid": "k1"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			f := newFixture(t, nil)
			f.success(f.run(tc.args...))
			ex := f.exchanges()
			if len(ex) != 1 || ex[0].path != tc.path {
				t.Fatalf("exchanges %+v, want one to %s", ex, tc.path)
			}
			for k, v := range tc.body {
				if ex[0].body[k] != v {
					t.Fatalf("body[%s] = %v, want %v (body %v)", k, ex[0].body[k], v, ex[0].body)
				}
			}
		})
	}
	f := newFixture(t, nil)
	for _, args := range [][]string{
		{"dns", "dnssec", "enable", "../x"},
		{"dns", "dnssec", "add", "example.com", "--dnskey", " ", "--flags", "257", "--algorithm", "13"},
		{"dns", "dnssec", "add", "example.com", "--dnskey", "AwEAAQ=="},
		{"dns", "dnssec", "delete", "a/b"},
	} {
		exit, out, err := f.run(args...)
		errorCode(t, exit, out, err, 2, "invalid_input")
	}
	for _, args := range [][]string{{"dns", "dnssec", "disable", "example.com"}, {"dns", "dnssec", "delete", "k1"}} {
		exit, out, err := f.run(append(args, "--non-interactive")...)
		errorCode(t, exit, out, err, 8, "confirmation_required")
	}
	v := f.success(f.run("dns", "dnssec", "enable", "example.com", "--dry-run"))
	if v["data"].(map[string]any)["dry_run"] != true {
		t.Fatal("enable --dry-run is not a plan")
	}
	if n := len(f.exchanges()); n != 0 {
		t.Fatalf("%d requests sent; validation, confirmation and dry-run must not reach the API", n)
	}
}

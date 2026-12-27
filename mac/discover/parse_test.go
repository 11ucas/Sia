package discover

import "testing"

func TestParseBrowseAndLookup(t *testing.T) {
	name, add, ok := ParseBrowseLine("12:00:00.000  Add        3  14 local.               _adb-tls-pairing._tcp. adb-ABC123", PairingService)
	if !ok || !add || name != "adb-ABC123" {
		t.Fatalf("browse %q %v %v", name, add, ok)
	}
	host, port, err := ParseLookup("DATE: ---\nadb-ABC123._adb-tls-pairing._tcp.local. can be reached at Pixel-8.local.:37123 (interface 14)\n")
	if err != nil {
		t.Fatal(err)
	}
	if host != "Pixel-8.local" || port != 37123 {
		t.Fatalf("%s %d", host, port)
	}
	if GUID("adb-ABC123") != "ABC123" {
		t.Fatalf("guid %s", GUID("adb-ABC123"))
	}
	if !PolicyDeniedOutput("DNSServiceBrowse failed: -65570") {
		t.Fatal("policy denied")
	}
}

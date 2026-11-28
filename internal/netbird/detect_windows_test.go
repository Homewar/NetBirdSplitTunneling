package netbird

import "testing"

func TestStatus(t *testing.T) {
	var s Status
	e := decode([]byte(`{"daemonStatus":"Connected","cliVersion":"0.78.2","netbirdIp":"100.90.1.8/16","peers":{"details":[{"status":"Connected","publicKey":"a","networks":["0.0.0.0/0"]},{"status":"Idle","publicKey":"b","networks":["::/0"]}]}}`), &s)
	if e != nil || s.ExitPeer4 == "" || s.ExitPeer6 != "" || s.IPv4.String() != "100.90.1.8" {
		t.Fatal(s, e)
	}
	if e := decode([]byte("{}"), &s); e == nil {
		t.Fatal("unexpected schema accepted")
	}
}

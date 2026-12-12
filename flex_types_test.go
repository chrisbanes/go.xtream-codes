package xtreamcodes

import (
	"encoding/json"
	"testing"
)

func TestAuthenticationResponseFlexInts(t *testing.T) {
	body := `{
		"user_info": {"active_cons": 2, "max_connections": "5", "is_trial": "0", "status": "Active"},
		"server_info": {"rtmp_port": "", "port": "80", "https_port": 443, "timestamp_now": 1700000000}
	}`

	var resp AuthenticationResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	checks := map[string]struct{ got, want FlexInt }{
		"rtmp_port":       {resp.ServerInfo.RTMPPort, 0},
		"port":            {resp.ServerInfo.Port, 80},
		"https_port":      {resp.ServerInfo.HTTPSPort, 443},
		"active_cons":     {resp.UserInfo.ActiveConnections, 2},
		"max_connections": {resp.UserInfo.MaxConnections, 5},
	}
	for name, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", name, c.got, c.want)
		}
	}
}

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

func TestStreamRatingRoundTrip(t *testing.T) {
	tests := []struct {
		name, in, value string
		nilRating       bool
	}{
		{"number", `[{"stream_id":1,"rating":7.5}]`, "7.5", false},
		{"integer", `[{"stream_id":1,"rating":8}]`, "8", false},
		{"string", `[{"stream_id":1,"rating":"7.5"}]`, "7.5", false},
		{"empty", `[{"stream_id":1,"rating":""}]`, "", false},
		{"n/A", `[{"stream_id":1,"rating":"n/A"}]`, "n/A", false},
		{"null", `[{"stream_id":1,"rating":null}]`, "", true},
		{"absent", `[{"stream_id":1}]`, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var streams []Stream
			if err := json.Unmarshal([]byte(tc.in), &streams); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			r := streams[0].Rating
			if (r == nil) != tc.nilRating || (r != nil && r.Value != tc.value) {
				t.Fatalf("Rating = %+v, want value %q (nil=%v)", r, tc.value, tc.nilRating)
			}
			if r == nil {
				return // null and absent both re-marshal without the key, as before.
			}
			out, err := json.Marshal(r)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var want struct{ Rating json.RawMessage }
			_ = json.Unmarshal([]byte(tc.in)[1:len(tc.in)-1], &want)
			if string(out) != string(want.Rating) {
				t.Errorf("marshal = %s, want %s", out, want.Rating)
			}
		})
	}

	var s Stream
	if err := json.Unmarshal([]byte(`{"rating":true}`), &s); err == nil {
		t.Error("rating true: want error")
	}
}

func TestFlexIntsTrimSpaces(t *testing.T) {
	var s Stream
	in := `{"stream_id":" 123 ","num":"7 ","category_id":" 4","tv_archive_duration":" 3 "}`
	if err := json.Unmarshal([]byte(in), &s); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if s.ID != 123 || s.Number != 7 || *s.CategoryID != 4 || s.TVArchiveDuration.Value != 3 {
		t.Fatalf("got id=%d num=%d category=%d archive=%d", s.ID, s.Number, *s.CategoryID, s.TVArchiveDuration.Value)
	}
	if out, _ := json.Marshal(s.TVArchiveDuration); string(out) != `"3"` {
		t.Errorf("tv_archive_duration marshal = %s, want \"3\"", out)
	}
}

func TestBase64ValueForms(t *testing.T) {
	tests := []struct{ in, want string }{
		{`"TmV3cw=="`, "News"},     // padded standard
		{`"TmV3cw"`, "News"},       // unpadded
		{`"Pz8+Pw=="`, "??>?"},     // standard alphabet
		{`"Pz8-Pw"`, "??>?"},       // URL-safe alphabet, unpadded
		{`"TmV3cw==\r\n"`, "News"}, // padded, line break after padding
		{`""`, ""},
	}
	for _, tc := range tests {
		var e EPGInfo
		if err := json.Unmarshal([]byte(`{"title":`+tc.in+`}`), &e); err != nil {
			t.Fatalf("%s: unmarshal: %v", tc.in, err)
		}
		if string(e.Title) != tc.want {
			t.Errorf("%s: Title = %q, want %q", tc.in, e.Title, tc.want)
		}
	}

	var e EPGInfo
	if err := json.Unmarshal([]byte(`{"title":null,"description":"TmV3cw"}`), &e); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	out, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back map[string]json.RawMessage
	_ = json.Unmarshal(out, &back)
	if string(back["title"]) != "null" || string(back["description"]) != `"TmV3cw=="` {
		t.Errorf("marshal title=%s description=%s", back["title"], back["description"])
	}
	if err := json.Unmarshal([]byte(`{"title":"!!"}`), &e); err == nil {
		t.Error("title \"!!\": want error")
	}
}

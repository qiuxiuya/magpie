package access

import (
	"testing"
	"time"
)

func TestCreateExpiringKeyWithLimit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	old := Now
	t.Cleanup(func() { Now = old })
	now := time.Now().UTC()
	Now = func() time.Time { return now }
	until := now.Add(time.Hour)
	in := Change{Name: "Laptop", Secret: "custom-client-key-001", Expires: &until, Limit: &Limit{Tokens: 100, Period: "day"}}
	bad := in
	bad.Expires = &now
	if _, err := Update("add-key", bad); err == nil {
		t.Fatal("accepted past expiry")
	}
	bad = in
	bad.Limit = &Limit{Tokens: -1}
	if _, err := Update("add-key", bad); err == nil {
		t.Fatal("accepted negative limit")
	}
	secret, err := Update("add-key", in)
	if err != nil || secret != in.Secret {
		t.Fatal(err)
	}
	keys, err := List()
	if err != nil || len(keys) != 1 || !keys[0].Expires.Equal(until) || keys[0].Limit == nil || keys[0].Limit.Tokens != 100 || keys[0].Secret != "" {
		t.Fatal("incorrect stored key", err)
	}
	who, err := Check(secret)
	if err != nil || who.Limit == nil || who.Limit.Tokens != 100 {
		t.Fatal("missing limit", err)
	}
	now = until
	if _, err = Check(secret); err == nil || Current(who) {
		t.Fatal("key still accepted at expiry")
	}
}

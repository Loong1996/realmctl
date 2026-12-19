package access

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOnlyOneCredential(t *testing.T) {
	for _, tc := range []struct {
		auth, old []string
		want      string
		form      bool
	}{
		{nil, nil, "", true},
		{[]string{"Bearer aa"}, nil, "aa", false},
		{nil, []string{"aa"}, "aa", false},
		{[]string{"Bearer aa", "Bearer aa"}, nil, "", false},
		{[]string{"Bearer aa"}, []string{"aa"}, "", false},
		{[]string{""}, nil, "", false},
		{nil, []string{"bb", "aa"}, "", false},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		for _, v := range tc.auth {
			r.Header.Add("Authorization", v)
		}
		for _, v := range tc.old {
			r.Header.Add("X-Realmctl-Token", v)
		}
		if got, form := Token(r); got != tc.want || form != tc.form {
			t.Fatal(tc, got, form)
		}
	}
}
func TestCooldownByTCPPeerIsBounded(t *testing.T) {
	l := new(Failures)
	r := httptest.NewRequest("POST", "/api/login", nil)
	now := time.Now()
	for i := 0; i < 2; i++ {
		r.RemoteAddr = fmt.Sprintf("[2001:db8::1]:%d", 1024+i)
		r.Header.Set("X-Forwarded-For", fmt.Sprintf("192.0.2.%d", i))
		if !l.attempt(r, 2, true, now) {
			t.Fatal("limited early")
		}
	}
	if l.attempt(r, 2, false, now) {
		t.Fatal("missing cooldown")
	}
	if !l.attempt(r, 2, false, now.Add(time.Minute)) {
		t.Fatal("cooldown did not expire")
	}
	for i := 0; i < maxSources+40; i++ {
		r.RemoteAddr = fmt.Sprintf("[2001:db8:1::%x]:4123", i)
		l.attempt(r, 2, true, now.Add(time.Minute))
	}
	if len(l.byIP) > maxSources {
		t.Fatal(len(l.byIP))
	}
}

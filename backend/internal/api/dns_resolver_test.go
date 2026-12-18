package api

import (
	"errors"
	"net"
	"testing"
)

func TestNormalizeDNSAddr(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"77.88.8.8", "77.88.8.8:53"},
		{"77.88.8.8:53", "77.88.8.8:53"},
		{" 8.8.8.8:5353 ", "8.8.8.8:5353"},
		{"2001:4860:4860::8888", "[2001:4860:4860::8888]:53"},
		{"[2001:4860:4860::8888]:53", "[2001:4860:4860::8888]:53"},
		{"   ", ""},
		{"", ""},
	}

	for _, tc := range cases {
		got := normalizeDNSAddr(tc.in)
		if got != tc.want {
			t.Errorf("normalizeDNSAddr(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestNewDNSClient(t *testing.T) {
	// Пустой список -> системный резолвер
	c := newDNSClient(nil)
	if len(c.resolvers) != 1 || c.resolvers[0] != net.DefaultResolver {
		t.Fatalf("ожидался системный резолвер при пустом списке серверов")
	}

	// Список с серверами -> по одному резолверу на каждый валидный адрес
	c2 := newDNSClient([]string{"77.88.8.8", " ", "8.8.8.8:53"})
	if len(c2.resolvers) != 2 {
		t.Fatalf("ожидалось 2 резолвера, получено %d", len(c2.resolvers))
	}
	for i, r := range c2.resolvers {
		if !r.PreferGo || r.Dial == nil {
			t.Errorf("резолвер #%d должен использовать PreferGo=true и кастомный Dial", i)
		}
	}
}

func TestIsDNSNotFound(t *testing.T) {
	notFoundErr := &net.DNSError{Err: "no such host", IsNotFound: true}
	if !isDNSNotFound(notFoundErr) {
		t.Errorf("ожидалось true для IsNotFound=true")
	}

	timeoutErr := &net.DNSError{Err: "i/o timeout", IsTimeout: true}
	if isDNSNotFound(timeoutErr) {
		t.Errorf("ожидалось false для таймаута")
	}

	if isDNSNotFound(errors.New("other error")) {
		t.Errorf("ожидалось false для произвольной ошибки")
	}
}


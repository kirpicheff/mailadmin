package api

import (
	"reflect"
	"testing"
)

func TestParseScopes(t *testing.T) {
	tests := []struct {
		raw  string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"mailbox:password", []string{"mailbox:password"}},
		{" mailboxes , aliases , mailboxes ", []string{"mailboxes", "aliases"}},
		{"domains,,aliases,", []string{"domains", "aliases"}},
	}

	for _, tt := range tests {
		got := parseScopes(tt.raw)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseScopes(%q) = %v, want %v", tt.raw, got, tt.want)
		}
	}
}

func TestNormalizeAndValidateScopes(t *testing.T) {
	tests := []struct {
		name      string
		scopeStr  string
		scopesArr []string
		want      string
		wantErr   bool
	}{
		{
			name:     "один валидный scope строкой",
			scopeStr: "mailbox:password",
			want:     "mailbox:password",
		},
		{
			name:     "несколько валидных scope строкой с дубликатами",
			scopeStr: "mailboxes, aliases, mailboxes",
			want:     "mailboxes,aliases",
		},
		{
			name:      "несколько валидных scope массивом",
			scopesArr: []string{"mailboxes", "aliases", "domains"},
			want:      "mailboxes,aliases,domains",
		},
		{
			name:      "наличие all сворачивается в all",
			scopesArr: []string{"mailboxes", "all"},
			want:      "all",
		},
		{
			name:    "пустой список дает ошибку",
			wantErr: true,
		},
		{
			name:     "неизвестный scope дает ошибку",
			scopeStr: "mailboxes,sieve",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeAndValidateScopes(tt.scopeStr, tt.scopesArr)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}


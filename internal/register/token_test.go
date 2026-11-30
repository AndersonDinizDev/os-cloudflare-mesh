package register

import (
	"encoding/base64"
	"errors"
	"testing"
)

func encodeToken(t *testing.T, payload string, urlSafe bool) string {
	t.Helper()
	var enc *base64.Encoding
	if urlSafe {
		enc = base64.RawURLEncoding
	} else {
		enc = base64.StdEncoding
	}
	return enc.EncodeToString([]byte(payload))
}

func TestParseTokenValid(t *testing.T) {
	payload := `{"a":"0123456789abcdef0123456789abcdef","t":"01a22cb2-831a-148f-9271-8ffda4985dc0","s":"secretsecretsecret"}`

	for _, urlSafe := range []bool{false, true} {
		raw := encodeToken(t, payload, urlSafe)

		token, err := ParseToken(raw)
		if err != nil {
			t.Fatalf("ParseToken(urlSafe=%v) error = %v", urlSafe, err)
		}
		if token.AccountTag != "0123456789abcdef0123456789abcdef" {
			t.Errorf("AccountTag = %q", token.AccountTag)
		}
		if token.TunnelID != "01a22cb2-831a-148f-9271-8ffda4985dc0" {
			t.Errorf("TunnelID = %q", token.TunnelID)
		}
		if token.TunnelSecret != "secretsecretsecret" {
			t.Errorf("TunnelSecret = %q", token.TunnelSecret)
		}
	}
}

func TestParseTokenErrors(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"empty", ""},
		{"not base64", "!!!not-base64!!!"},
		{"not json", base64.StdEncoding.EncodeToString([]byte("plain text"))},
		{"missing fields", base64.StdEncoding.EncodeToString([]byte(`{"a":"x"}`))},
		{"empty object", base64.StdEncoding.EncodeToString([]byte(`{}`))},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseToken(tc.raw); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("ParseToken() error = %v, want ErrInvalidToken", err)
			}
		})
	}
}

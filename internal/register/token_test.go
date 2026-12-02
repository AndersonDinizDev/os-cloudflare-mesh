package register

import (
	"encoding/base64"
	"errors"
	"fmt"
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
			t.Fatalf("ParseToken(urlSafe=%v) error = %v, want nil", urlSafe, err)
		}
		if token.AccountTag != "0123456789abcdef0123456789abcdef" {
			t.Errorf("ParseToken().AccountTag = %q, want %q", token.AccountTag, "0123456789abcdef0123456789abcdef")
		}
		if token.TunnelID != "01a22cb2-831a-148f-9271-8ffda4985dc0" {
			t.Errorf("ParseToken().TunnelID = %q, want %q", token.TunnelID, "01a22cb2-831a-148f-9271-8ffda4985dc0")
		}
		if token.TunnelSecret != "secretsecretsecret" {
			t.Errorf("ParseToken().TunnelSecret = %q, want %q", token.TunnelSecret, "secretsecretsecret")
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

func ExampleParseToken() {
	token, err := ParseToken("eyJhIjoiMDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWYiLCJ0IjoiMDFhMjJjYjItODMxYS0xNDhmLTkyNzEtOGZmZGE0OTg1ZGMwIiwicyI6InNlY3JldCJ9")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(token.AccountTag)
	// Output:
	// 0123456789abcdef0123456789abcdef
}

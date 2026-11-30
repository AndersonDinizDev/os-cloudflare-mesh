// Package register handles Cloudflare Mesh node enrollment.
package register

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrInvalidToken is returned when the token cannot be decoded or is incomplete.
var ErrInvalidToken = errors.New("cloudflare mesh: invalid node token")

const (
	tokenKeyAccountTag   = "a"
	tokenKeyTunnelID     = "t"
	tokenKeyTunnelSecret = "s"
	expectedTokenFields  = 3
)

// NodeToken is the decoded form of the node token shown in the Cloudflare panel.
type NodeToken struct {
	AccountTag   string
	TunnelID     string
	TunnelSecret string

	// raw is kept to forward the exact token to the API. It is unexported so
	// it can never be printed by accident when the struct is serialized.
	raw string
}

// ParseToken decodes the base64 JSON token from the Cloudflare dashboard.
func ParseToken(raw string) (*NodeToken, error) {
	if raw == "" {
		return nil, fmt.Errorf("%w: empty", ErrInvalidToken)
	}

	decoded, err := decodeBase64(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	var fields map[string]string
	if err := json.Unmarshal(decoded, &fields); err != nil {
		return nil, fmt.Errorf("%w: not a JSON object", ErrInvalidToken)
	}

	token := &NodeToken{
		AccountTag:   fields[tokenKeyAccountTag],
		TunnelID:     fields[tokenKeyTunnelID],
		TunnelSecret: fields[tokenKeyTunnelSecret],
	}
	if token.AccountTag == "" || token.TunnelID == "" || token.TunnelSecret == "" {
		return nil, fmt.Errorf("%w: need %d keys", ErrInvalidToken, expectedTokenFields)
	}
	token.raw = raw

	return token, nil
}

func decodeBase64(raw string) ([]byte, error) {
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}

	var lastErr error
	for _, enc := range encodings {
		out, err := enc.DecodeString(raw)
		if err == nil {
			return out, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// Package register handles Cloudflare Mesh node enrollment.
//
// The enrollment flow was validated against the live API:
//
//	POST https://api.cloudflareclient.com/v1/accounts/{account_tag}/warp_connector
//	Authorization: Bearer {tunnel_secret}
//
// The panel token is base64-encoded JSON with three fields:
// account tag, tunnel id and tunnel secret.
package register

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

// Field names used by the Cloudflare panel token (short keys).
const (
	tokenKeyAccountTag    = "a"
	tokenKeyTunnelID      = "t"
	tokenKeyTunnelSecret  = "s"
	expectedTokenPartsNum = 3
)

// ErrInvalidToken is returned when the token cannot be decoded or is incomplete.
var ErrInvalidToken = errors.New("cloudflare mesh: invalid node token")

// NodeToken is the decoded form of the node token shown in the Cloudflare panel.
type NodeToken struct {
	AccountTag   string
	TunnelID     string
	TunnelSecret string
}

// ParseToken decodes the base64 JSON token copied from the Cloudflare dashboard.
//
// The token is accepted both with and without base64 padding and with the
// URL-safe alphabet, because the dashboard has emitted both over time.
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
		return nil, fmt.Errorf("%w: missing field (need %d keys)", ErrInvalidToken, expectedTokenPartsNum)
	}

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

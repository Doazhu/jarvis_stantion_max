package providers

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
)

// Verify the documented Basic encoding in memory. Report no decoded fields.
func (c *Client) ValidBasic() bool {
	b, err := base64.StdEncoding.DecodeString(c.auth.basic)
	if err != nil {
		b, err = base64.RawStdEncoding.DecodeString(c.auth.basic)
	}
	if err != nil {
		return false
	}
	defer clear(b)
	id, p, ok := strings.Cut(string(b), ":")
	return ok && len(id) > 0 && len(p) > 0
}

// A request without credentials. A 401/403 is enough to confirm the transport.
func (c *Client) CheckTLS(ctx context.Context, service string) Meta {
	cl, endpoint := c.giga, OAuthURL
	switch service {
	case "api":
		endpoint = GigaURL + "/models"
	case "polza":
		cl, endpoint = c.polza, PolzaURL+"/models"
	case "oauth":
	default:
		return Meta{Issue: "service_unknown"}
	}
	r, _ := http.NewRequestWithContext(ctx, "HEAD", endpoint, nil)
	res, err := cl.Do(r)
	if err != nil {
		return Meta{Issue: transportIssue(err)}
	}
	defer res.Body.Close()
	if res.TLS == nil || len(res.TLS.VerifiedChains) == 0 {
		return Meta{Issue: "unverified"}
	}
	return Meta{HTTP: res.StatusCode}
}

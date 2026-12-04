package botx

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	vlog "github.com/lavr/express-botx/internal/log"
)

// ChatLinkOptions controls access to an invitation. LinkType is public,
// corporate, trusts or server. Nil AccessCode means no password (an empty
// string is normalized to nil); nil LinkTTL means permanent, otherwise it is
// a positive number of seconds. Nonempty passwords are preserved verbatim.
type ChatLinkOptions struct {
	LinkType   string  `json:"link_type"`
	AccessCode *string `json:"access_code"`
	LinkTTL    *int64  `json:"link_ttl"`
}

// CreateChatLinkRequest is the body of chats/create_link. The bot must be an
// administrator of ChatID. BotX does not provide idempotency for this call.
type CreateChatLinkRequest struct {
	ChatID string          `json:"chat_id"`
	Link   ChatLinkOptions `json:"link"`
}

// Validate checks values without performing I/O. Adapters managing their own
// tokens should call this before authenticating. CreateChatLink also validates.
func (r *CreateChatLinkRequest) Validate() error {
	if r == nil {
		return errors.New("create chat link: request is required")
	}
	id := r.ChatID
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return errors.New("create chat link: chat_id must be a UUID")
	}
	compact := strings.ReplaceAll(id, "-", "")
	if _, err := hex.DecodeString(compact); err != nil || len(compact) != 32 {
		return errors.New("create chat link: chat_id must be a UUID")
	}
	switch r.Link.LinkType {
	case "public", "corporate", "trusts", "server":
	default:
		return errors.New("create chat link: link_type must be public, corporate, trusts or server")
	}
	if r.Link.LinkTTL != nil && *r.Link.LinkTTL <= 0 {
		return errors.New("create chat link: link_ttl must be a positive integer in seconds")
	}
	return nil
}

// ChatLink contains confirmed settings and the exact URL returned by BotX.
// The password is deliberately excluded. No invitation ID is supplied by BotX.
type ChatLink struct {
	URL      string `json:"url"`
	LinkType string `json:"link_type"`
	LinkTTL  *int64 `json:"link_ttl"`
}

// ErrOutcomeUnknown means creation may have happened. Never automatically
// recreate an invitation after this error; resolve its outcome manually.
var ErrOutcomeUnknown = errors.New("chat link creation outcome is unknown")

// ChatLinkError is a sanitized operation failure. Stage is auth or mutation;
// Outcome is not_created or unknown. Reason is an allowlisted value, never a
// raw server error. No request/response body or underlying transport error is
// retained. Timeout and context cancellation remain detectable.
type ChatLinkError struct {
	Stage      string
	Outcome    string
	StatusCode int
	Reason     string
	TimedOut   bool
	cause      error
}

func (e *ChatLinkError) Error() string {
	if e.Outcome == "unknown" {
		return "create chat link: outcome_unknown; creation may have succeeded; do not retry automatically"
	}
	if e.Stage == "auth" {
		return "create chat link: authentication failed; link was not created"
	}
	switch e.Reason {
	case "no_permission_for_operation":
		return "create chat link: the bot must be a chat administrator; link was not created"
	case "chat_not_found":
		return "create chat link: chat not found; link was not created"
	default:
		return "create chat link: request was rejected or cancelled before creation"
	}
}

// Is exposes only stage-appropriate, safe classifications.
func (e *ChatLinkError) Is(target error) bool {
	switch target {
	case ErrOutcomeUnknown:
		return e.Outcome == "unknown"
	case ErrUnauthorized:
		return e.Outcome == "not_created" && e.StatusCode == http.StatusUnauthorized
	case ErrNoPermission:
		return e.Stage == "mutation" && e.Outcome == "not_created" && e.Reason == "no_permission_for_operation"
	case ErrNotFound:
		return e.Stage == "mutation" && e.Outcome == "not_created" && e.Reason == "chat_not_found"
	}
	return false
}

// Unwrap retains only context cancellation, never the upstream error/body.
func (e *ChatLinkError) Unwrap() error { return e.cause }

// NewChatLinkAuthError safely adapts authentication failures for callers that
// manage tokens outside Client. Authentication failures never mean an unknown
// mutation, even if obtaining a token itself timed out or returned 403/404.
func NewChatLinkAuthError(err error) *ChatLinkError {
	return chatLinkFailure("auth", "not_created", 0, "", err)
}

func chatLinkFailure(stage, outcome string, status int, reason string, err error) *ChatLinkError {
	e := &ChatLinkError{Stage: stage, Outcome: outcome, StatusCode: status, Reason: reason, cause: contextCause(err)}
	var timeout net.Error
	e.TimedOut = errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout()
	return e
}

const maxChatLinkResponse = 64 << 10

// CreateChatLink creates an invitation, requiring chat administrator rights.
// A nil TTL/password makes a permanent/password-free link. The response must
// confirm all requested settings. Only an explicit 401 permits a single retry
// with a refreshed token; transport failures and untrusted responses return
// ErrOutcomeUnknown and are never retried. Caller cancellation is honored.
func (c *Client) CreateChatLink(ctx context.Context, in *CreateChatLinkRequest) (*ChatLink, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	req := *in
	if req.Link.AccessCode != nil && *req.Link.AccessCode == "" {
		req.Link.AccessCode = nil
	}
	if err := ctx.Err(); err != nil {
		return nil, chatLinkFailure("mutation", "not_created", 0, "", err)
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, errors.New("create chat link: cannot encode request")
	}
	tok, gen, err := c.currentToken(ctx)
	if err != nil {
		return nil, NewChatLinkAuthError(err)
	}
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, chatLinkFailure("mutation", "not_created", 0, "", err)
		}
		resp, attempted, err := c.sendChatLink(ctx, payload, tok)
		if err != nil {
			outcome := "unknown"
			if !attempted {
				outcome = "not_created"
			}
			return nil, chatLinkFailure("mutation", outcome, 0, "", err)
		}
		if resp.StatusCode == http.StatusUnauthorized {
			// The headers prove rejection; never read a potentially broken or huge body.
			resp.Body.Close() //nolint:errcheck // best-effort close
			if attempt == 0 && c.signature != "" {
				tok, _, err = c.renewToken(ctx, gen)
				if err != nil {
					return nil, NewChatLinkAuthError(err)
				}
				continue
			}
			return nil, chatLinkFailure("auth", "not_created", http.StatusUnauthorized, "", nil)
		}
		return decodeChatLinkResponse(resp, req.Link)
	}
}

// sendChatLink reports whether the request reached http.Client.Do, so a local
// request construction failure cannot be mistaken for an unknown mutation.
func (c *Client) sendChatLink(ctx context.Context, payload []byte, tok string) (*http.Response, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v3/botx/chats/create_link", bytes.NewReader(payload))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	hc := *c.httpClient
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	vlog.V2("create chat link: POST (request and response bodies suppressed)")
	resp, err := hc.Do(req)
	return resp, true, err
}

func decodeChatLinkResponse(resp *http.Response, opts ChatLinkOptions) (*ChatLink, error) {
	defer resp.Body.Close() //nolint:errcheck // best-effort close
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxChatLinkResponse+1))
	code := resp.StatusCode
	vlog.V1("create chat link: HTTP %d", code)
	if code == http.StatusForbidden || code == http.StatusNotFound {
		reason := ""
		if err == nil && len(body) <= maxChatLinkResponse {
			_, candidate := envelopeOf(body)
			if code == http.StatusForbidden && candidate == "no_permission_for_operation" || code == http.StatusNotFound && candidate == "chat_not_found" {
				reason = candidate
			}
		}
		return nil, chatLinkFailure("mutation", "not_created", code, reason, err)
	}
	if err != nil || len(body) > maxChatLinkResponse || code < 200 || code > 299 {
		return nil, chatLinkFailure("mutation", "unknown", code, "", err)
	}
	result, err := confirmedChatLink(body, opts)
	if err != nil {
		return nil, chatLinkFailure("mutation", "unknown", code, "", nil)
	}
	return result, nil
}

func confirmedChatLink(body []byte, opts ChatLinkOptions) (*ChatLink, error) {
	var env struct {
		Status string                     `json:"status"`
		Result map[string]json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.Status != "ok" || env.Result == nil {
		return nil, errors.New("invalid envelope")
	}
	for _, key := range []string{"url", "link_type", "access_code", "link_ttl"} {
		if _, ok := env.Result[key]; !ok {
			return nil, fmt.Errorf("missing %s", key)
		}
	}
	var result ChatLink
	var password *string
	if err := json.Unmarshal(env.Result["url"], &result.URL); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(env.Result["link_type"], &result.LinkType); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(env.Result["link_ttl"], &result.LinkTTL); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(env.Result["access_code"], &password); err != nil {
		return nil, err
	}
	u, err := url.Parse(result.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("invalid URL")
	}
	if result.LinkType != opts.LinkType || !sameLinkTTL(result.LinkTTL, opts.LinkTTL) || linkPassword(password) != linkPassword(opts.AccessCode) {
		return nil, errors.New("settings differ")
	}
	return &result, nil
}

func sameLinkTTL(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
func linkPassword(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

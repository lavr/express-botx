package botx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	vlog "github.com/lavr/express-botx/internal/log"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const inviteURL = "https://links.example.test/join/chat/test-invitation"

func TestCreateChatLink_Contract(t *testing.T) {
	for _, typ := range []string{"public", "corporate", "trusts", "server"} {
		t.Run(typ, func(t *testing.T) {
			for _, protected := range []bool{false, true} {
				name := "permanent"
				if protected {
					name = "password and ttl"
				}
				t.Run(name, func(t *testing.T) {
					req := CreateChatLinkRequest{ChatID: testChatID, Link: ChatLinkOptions{LinkType: typ}}
					if protected {
						password, ttl := "  password  ", int64(3600)
						req.Link.AccessCode = &password
						req.Link.LinkTTL = &ttl
					}
					calls := 0
					srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						calls++
						if r.Method != "POST" || r.URL.Path != "/api/v3/botx/chats/create_link" || r.Header.Get("Authorization") != "Bearer token" || r.Header.Get("Content-Type") != "application/json" {
							t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
						}
						var got map[string]json.RawMessage
						if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
							t.Error(err)
						}
						want, _ := json.Marshal(req)
						var wantMap map[string]json.RawMessage
						_ = json.Unmarshal(want, &wantMap)
						if string(got["chat_id"]) != string(wantMap["chat_id"]) || string(got["link"]) != string(wantMap["link"]) || len(got) != 2 {
							t.Errorf("wrong payload: %s", got)
						}
						result := map[string]any{"url": inviteURL, "link_type": typ, "access_code": req.Link.AccessCode, "link_ttl": req.Link.LinkTTL}
						_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "result": result})
					}))
					defer srv.Close()
					result, err := NewWithToken(srv.URL, "token").CreateChatLink(t.Context(), &req)
					if err != nil {
						t.Fatal(err)
					}
					if result.URL != inviteURL || result.LinkType != typ || calls != 1 {
						t.Fatalf("unexpected result/calls: %+v %d", result, calls)
					}
					raw, _ := json.Marshal(result)
					var fields map[string]any
					_ = json.Unmarshal(raw, &fields)
					if _, ok := fields["access_code"]; ok {
						t.Fatal("password exposed in result")
					}
				})
			}
		})
	}
}

func TestCreateChatLink_InvalidBeforeAuth(t *testing.T) {
	for _, tc := range []struct {
		name, chat, typ string
		ttl             *int64
	}{
		{name: "bad UUID", chat: "../chat", typ: "trusts"},
		{name: "missing type", chat: testChatID},
		{name: "unknown type", chat: testChatID, typ: "invalid"},
		{name: "zero ttl", chat: testChatID, typ: "trusts", ttl: new(int64)},
		{name: "negative ttl", chat: testChatID, typ: "trusts", ttl: ptrInt64(-1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
			defer srv.Close()
			c, _ := New(srv.URL, testBotID, testSecret)
			_, err := c.CreateChatLink(context.Background(), &CreateChatLinkRequest{ChatID: tc.chat, Link: ChatLinkOptions{LinkType: tc.typ, LinkTTL: tc.ttl}})
			if err == nil || calls != 0 {
				t.Fatalf("err=%v calls=%d", err, calls)
			}
		})
	}
}

func ptrInt64(v int64) *int64 { return &v }

func inviteBody() string {
	return `{"status":"ok","result":{"url":"` + inviteURL + `","link_type":"trusts","access_code":null,"link_ttl":null}}`
}
func inviteRequest() *CreateChatLinkRequest {
	return &CreateChatLinkRequest{ChatID: testChatID, Link: ChatLinkOptions{LinkType: "trusts"}}
}

type linkRoundTrip func(*http.Request) (*http.Response, error)

func (f linkRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func linkHTTPResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

type brokenLinkBody struct{ failure error }

func (b brokenLinkBody) Read([]byte) (int, error) {
	if b.failure != nil {
		return 0, b.failure
	}
	return 0, io.ErrUnexpectedEOF
}
func (brokenLinkBody) Close() error { return nil }

func TestCreateChatLink_ResponseMatrix(t *testing.T) {
	for _, tc := range []struct {
		name     string
		code     int
		body     string
		unknown  bool
		sentinel error
	}{
		{"empty", 200, "", true, nil},
		{"invalid JSON", 200, "{", true, nil},
		{"empty result", 200, `{"status":"ok","result":{}}`, true, nil},
		{"missing status", 200, strings.Replace(inviteBody(), `"status":"ok",`, "", 1), true, nil},
		{"error envelope", 200, strings.Replace(inviteBody(), `"ok"`, `"error"`, 1), true, nil},
		{"null result", 200, `{"status":"ok","result":null}`, true, nil},
		{"array result", 200, `{"status":"ok","result":[]}`, true, nil},
		{"null URL", 200, strings.Replace(inviteBody(), `"`+inviteURL+`"`, `null`, 1), true, nil},
		{"missing TTL", 200, strings.Replace(inviteBody(), `,"link_ttl":null`, "", 1), true, nil},
		{"missing password", 200, strings.Replace(inviteBody(), `"access_code":null,`, "", 1), true, nil},
		{"missing type", 200, strings.Replace(inviteBody(), `"link_type":"trusts",`, "", 1), true, nil},
		{"wrong type", 200, strings.Replace(inviteBody(), `"trusts"`, `"public"`, 1), true, nil},
		{"wrong TTL", 200, strings.Replace(inviteBody(), `"link_ttl":null`, `"link_ttl":3600`, 1), true, nil},
		{"wrong password", 200, strings.Replace(inviteBody(), `"access_code":null`, `"access_code":"secret"`, 1), true, nil},
		{"relative URL", 200, strings.Replace(inviteBody(), inviteURL, "/relative", 1), true, nil},
		{"URL userinfo", 200, strings.Replace(inviteBody(), inviteURL, "https://secret@links.test/a", 1), true, nil},
		{"wrong scheme", 200, strings.Replace(inviteBody(), inviteURL, "javascript:secret", 1), true, nil},
		{"large", 200, strings.Repeat("x", maxChatLinkResponse+1), true, nil},
		{"bad request", 400, `{"status":"error"}`, true, nil},
		{"conflict", 409, `{"status":"error"}`, true, nil},
		{"unprocessable", 422, `{"status":"error"}`, true, nil},
		{"timeout status", 408, "", true, nil},
		{"server error", 500, `{"reason":"chat_not_found"}`, true, nil},
		{"redirect", 307, "", true, nil},
		{"unauthorized", 401, "broken", false, ErrUnauthorized},
		{"forbidden", 403, `{"status":"error","reason":"no_permission_for_operation"}`, false, ErrNoPermission},
		{"not found", 404, `{"status":"error","reason":"chat_not_found"}`, false, ErrNotFound},
		{"unconfirmed forbidden", 403, "broken", false, nil},
		{"unconfirmed not found", 404, "broken", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			hc := &http.Client{Transport: linkRoundTrip(func(*http.Request) (*http.Response, error) { calls++; return linkHTTPResponse(tc.code, tc.body), nil })}
			result, err := NewWithToken("https://bot.test", "token", WithHTTPClient(hc)).CreateChatLink(t.Context(), inviteRequest())
			if result != nil || err == nil || calls != 1 {
				t.Fatalf("result=%v err=%v calls=%d", result, err, calls)
			}
			if errors.Is(err, ErrOutcomeUnknown) != tc.unknown {
				t.Errorf("unknown=%v err=%v", tc.unknown, err)
			}
			if tc.sentinel != nil && !errors.Is(err, tc.sentinel) {
				t.Errorf("missing sentinel %v: %v", tc.sentinel, err)
			}
			var detail *ChatLinkError
			if !errors.As(err, &detail) || detail.StatusCode != tc.code {
				t.Fatalf("missing status: %v", err)
			}
			var raw *APIError
			if errors.As(err, &raw) {
				t.Fatal("raw APIError exposed")
			}
			if tc.sentinel == nil && (errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoPermission)) {
				t.Fatal("unconfirmed exact reason")
			}
		})
	}
}

func TestCreateChatLink_RefreshAndAuthStages(t *testing.T) {
	for _, tc := range []struct {
		name                string
		authFail            int
		after401            bool
		body                string
		secondStatus        int
		wantAuth, wantPosts int
		unknown             bool
	}{
		{name: "refresh", body: "broken", secondStatus: 200, wantAuth: 2, wantPosts: 2},
		{name: "large 401", body: strings.Repeat("x", maxChatLinkResponse+1), secondStatus: 200, wantAuth: 2, wantPosts: 2},
		{name: "cut 401", body: "cut", secondStatus: 200, wantAuth: 2, wantPosts: 2},
		{name: "second 401", secondStatus: 401, wantAuth: 2, wantPosts: 2},
		{name: "unknown second attempt", secondStatus: 500, wantAuth: 2, wantPosts: 2, unknown: true},
		{name: "token 403", authFail: 403, wantAuth: 1},
		{name: "token 404", authFail: 404, wantAuth: 1},
		{name: "refresh 403", authFail: 403, after401: true, wantAuth: 2, wantPosts: 1},
		{name: "refresh 404", authFail: 404, after401: true, wantAuth: 2, wantPosts: 1},
		{name: "token timeout", authFail: 504, wantAuth: 1},
		{name: "refresh timeout", authFail: 504, after401: true, wantAuth: 2, wantPosts: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auth, posts := 0, 0
			hc := &http.Client{Transport: linkRoundTrip(func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "/token") {
					auth++
					if tc.authFail != 0 && (!tc.after401 || auth == 2) {
						if tc.authFail == 504 {
							return nil, context.DeadlineExceeded
						}
						return linkHTTPResponse(tc.authFail, `{"reason":"chat_not_found"}`), nil
					}
					return linkHTTPResponse(200, fmt.Sprintf(`{"status":"ok","result":"token-%d"}`, auth)), nil
				}
				posts++
				if posts == 1 {
					resp := linkHTTPResponse(401, tc.body)
					if tc.body == "cut" {
						resp.Body = brokenLinkBody{}
					}
					return resp, nil
				}
				return linkHTTPResponse(tc.secondStatus, inviteBody()), nil
			})}
			c, _ := New("https://bot.test", testBotID, testSecret, WithHTTPClient(hc))
			_, err := c.CreateChatLink(t.Context(), inviteRequest())
			if auth != tc.wantAuth || posts != tc.wantPosts {
				t.Fatalf("auth=%d posts=%d", auth, posts)
			}
			if tc.secondStatus == 200 && tc.authFail == 0 {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var detail *ChatLinkError
			if !errors.As(err, &detail) || errors.Is(err, ErrOutcomeUnknown) != tc.unknown {
				t.Fatalf("err=%v", err)
			}
			if tc.authFail != 0 && (detail.Stage != "auth" || detail.Outcome != "not_created" || errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoPermission)) {
				t.Fatalf("wrong auth classification: %+v", detail)
			}
		})
	}
}

func TestCreateChatLink_CancellationAndTransport(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pre     bool
		failure error
	}{
		{"pre-cancelled", true, context.Canceled},
		{"transport timeout", false, context.DeadlineExceeded},
		{"transport cancelled", false, context.Canceled},
		{"transport lost", false, io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.pre {
				cancel()
			}
			calls := 0
			hc := &http.Client{Transport: linkRoundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Context() != ctx {
					t.Error("context not propagated")
				}
				return nil, tc.failure
			})}
			_, err := NewWithToken("https://bot.test", "token", WithHTTPClient(hc)).CreateChatLink(ctx, inviteRequest())
			want := 1
			if tc.pre {
				want = 0
			}
			if calls != want || errors.Is(err, ErrOutcomeUnknown) == tc.pre {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
			if tc.failure != io.ErrUnexpectedEOF && !errors.Is(err, tc.failure) {
				t.Fatalf("missing context cause: %v", err)
			}
		})
	}
}

func TestCreateChatLink_CutResponse(t *testing.T) {
	for _, code := range []int{200, 403, 404} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			hc := &http.Client{Transport: linkRoundTrip(func(*http.Request) (*http.Response, error) {
				r := linkHTTPResponse(code, "")
				r.Body = brokenLinkBody{}
				return r, nil
			})}
			_, err := NewWithToken("https://bot.test", "token", WithHTTPClient(hc)).CreateChatLink(t.Context(), inviteRequest())
			if err == nil || errors.Is(err, ErrOutcomeUnknown) != (code == 200) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestCreateChatLink_RedirectDoesNotReplay(t *testing.T) {
	var forwarded atomic.Int32
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { forwarded.Add(1) }))
	defer dest.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dest.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	hc := &http.Client{Timeout: time.Second}
	_, err := NewWithToken(srv.URL, "token", WithHTTPClient(hc)).CreateChatLink(t.Context(), inviteRequest())
	if !errors.Is(err, ErrOutcomeUnknown) || forwarded.Load() != 0 || hc.CheckRedirect != nil {
		t.Fatalf("err=%v forwarded=%d", err, forwarded.Load())
	}
}

func TestCreateChatLink_Concurrent(t *testing.T) {
	var posts atomic.Int32
	_, c := newFake(t, func(w http.ResponseWriter, r *http.Request, token string) {
		posts.Add(1)
		_, _ = io.WriteString(w, inviteBody())
	})
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if _, err := c.CreateChatLink(t.Context(), inviteRequest()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if posts.Load() != 12 {
		t.Fatalf("posts=%d", posts.Load())
	}
}

func TestCreateChatLink_SecretsStayOutOfDiagnostics(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "diagnostics")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	previous, level := os.Stderr, vlog.Level
	os.Stderr = file
	vlog.Level = 3
	defer func() { os.Stderr = previous; vlog.Level = level }()
	password := "SENSITIVE_PASSWORD_MARKER"
	hc := &http.Client{Transport: linkRoundTrip(func(*http.Request) (*http.Response, error) { return nil, fmt.Errorf("%s %s", password, inviteURL) })}
	_, gotErr := NewWithToken("https://bot.test", "SENSITIVE_TOKEN_MARKER", WithHTTPClient(hc)).CreateChatLink(t.Context(), &CreateChatLinkRequest{ChatID: testChatID, Link: ChatLinkOptions{LinkType: "trusts", AccessCode: &password}})
	raw, _ := json.Marshal(gotErr)
	_, _ = file.Seek(0, 0)
	logs, _ := io.ReadAll(file)
	for _, secret := range []string{password, inviteURL, "SENSITIVE_TOKEN_MARKER"} {
		if strings.Contains(gotErr.Error()+string(raw)+string(logs), secret) {
			t.Fatal("secret leaked")
		}
	}
	var apiErr *APIError
	if errors.As(gotErr, &apiErr) {
		t.Fatal("raw response exposed")
	}
}

func TestCreateChatLink_EmptyPasswordAndNilRequest(t *testing.T) {
	calls := 0
	hc := &http.Client{Transport: linkRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		data, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(data), `"access_code":null`) {
			t.Error("empty password not normalized")
		}
		return linkHTTPResponse(200, strings.Replace(inviteBody(), `"access_code":null`, `"access_code":""`, 1)), nil
	})}
	c := NewWithToken("https://bot.test", "token", WithHTTPClient(hc))
	if _, err := c.CreateChatLink(t.Context(), nil); err == nil || calls != 0 {
		t.Fatal("nil request was sent")
	}
	empty := ""
	req := inviteRequest()
	req.Link.AccessCode = &empty
	if _, err := c.CreateChatLink(t.Context(), req); err != nil {
		t.Fatal(err)
	}
}

func TestCreateChatLink_TimeoutAndLostResponse(t *testing.T) {
	for _, name := range []string{"timeout", "lost response"} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				_, _ = io.Copy(io.Discard, r.Body)
				if name == "timeout" {
					<-r.Context().Done()
					return
				}
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				_ = conn.Close()
			}))
			defer srv.Close()
			c := NewWithToken(srv.URL, "token", WithTimeout(50*time.Millisecond))
			_, err := c.CreateChatLink(t.Context(), inviteRequest())
			var detail *ChatLinkError
			if !errors.Is(err, ErrOutcomeUnknown) || !errors.As(err, &detail) || calls.Load() != 1 {
				t.Fatalf("calls=%d err=%v", calls.Load(), err)
			}
			if name == "timeout" && !detail.TimedOut {
				t.Fatal("timeout not preserved")
			}
		})
	}
}

func TestCreateChatLink_BodyAndAuthSecrets(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "diagnostics")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	previous, level := os.Stderr, vlog.Level
	os.Stderr = file
	vlog.Level = 3
	defer func() { os.Stderr = previous; vlog.Level = level }()
	password := "PRIVATE_ACCESS_CODE_MARKER"
	for _, code := range []int{200, 403, 500} {
		hc := &http.Client{Transport: linkRoundTrip(func(*http.Request) (*http.Response, error) {
			return linkHTTPResponse(code, `{"status":"error","reason":"`+password+`","url":"`+inviteURL+`"}`), nil
		})}
		_, err := NewWithToken("https://bot.test", "PRIVATE_TOKEN_MARKER", WithHTTPClient(hc)).CreateChatLink(t.Context(), inviteRequest())
		if err == nil {
			t.Fatal("expected error")
		}
		raw, _ := json.Marshal(err)
		if strings.Contains(err.Error()+string(raw), password) || strings.Contains(err.Error()+string(raw), inviteURL) {
			t.Fatal("upstream body leaked")
		}
	}
	hc := &http.Client{Transport: linkRoundTrip(func(r *http.Request) (*http.Response, error) {
		return linkHTTPResponse(404, `{"reason":"`+password+`","url":"`+inviteURL+`"}`), nil
	})}
	c, _ := New("https://bot.test", testBotID, testSecret, WithHTTPClient(hc))
	_, err = c.CreateChatLink(t.Context(), inviteRequest())
	raw, _ := json.Marshal(err)
	_, _ = file.Seek(0, 0)
	logs, _ := io.ReadAll(file)
	for _, secret := range []string{password, inviteURL, "PRIVATE_TOKEN_MARKER", BuildSignature(testBotID, testSecret)} {
		if strings.Contains(err.Error()+string(raw)+string(logs), secret) {
			t.Fatal("secret leaked through auth/response diagnostics")
		}
	}
}

func TestCreateChatLink_InvalidEndpointIsNotAttempted(t *testing.T) {
	_, err := NewWithToken("http://%invalid", "token").CreateChatLink(t.Context(), inviteRequest())
	var detail *ChatLinkError
	if !errors.As(err, &detail) || detail.Outcome != "not_created" || errors.Is(err, ErrOutcomeUnknown) {
		t.Fatalf("err=%v", err)
	}
}

func TestCreateChatLink_ConcurrentRefresh(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request, token string) {
		if token == "tok-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, inviteBody())
	})
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if _, err := c.CreateChatLink(t.Context(), inviteRequest()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.issued != 2 {
		t.Fatalf("token requests=%d, want initial auth and one shared refresh", f.issued)
	}
}

func TestCreateChatLink_RejectionPreservesContext(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
			t.Run(fmt.Sprintf("%d/%s", status, cause), func(t *testing.T) {
				hc := &http.Client{Transport: linkRoundTrip(func(*http.Request) (*http.Response, error) {
					resp := linkHTTPResponse(status, "")
					resp.Body = brokenLinkBody{failure: cause}
					return resp, nil
				})}
				_, err := NewWithToken("https://bot.test", "token", WithHTTPClient(hc)).CreateChatLink(t.Context(), inviteRequest())
				var detail *ChatLinkError
				if !errors.As(err, &detail) || detail.Outcome != "not_created" || detail.StatusCode != status || !errors.Is(err, cause) || detail.TimedOut != (cause == context.DeadlineExceeded) {
					t.Fatalf("classification: %+v", err)
				}
			})
		}
	}
}

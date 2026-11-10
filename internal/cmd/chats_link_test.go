package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

const cliInviteURL = "https://links.example.test/join/chat/cli-test"

func isolateInviteCLI(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "EXPRESS_BOTX_") {
			t.Setenv(key, "")
		}
	}
}

func TestChatsCreateLink_OutputAndBotSelection(t *testing.T) {
	for _, tc := range []struct {
		name, format, bot string
		protected, env    bool
	}{
		{name: "bound bot text"},
		{name: "explicit bot JSON", format: "json", bot: "father-bot", protected: true},
		{name: "env overrides config", env: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateInviteCLI(t)
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "POST" || r.URL.Path != "/api/v3/botx/chats/create_link" {
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
				want := "Bearer bound-token"
				if tc.bot != "" {
					want = "Bearer explicit-token"
				}
				if tc.env {
					want = "Bearer env-token"
				}
				if r.Header.Get("Authorization") != want {
					t.Errorf("wrong bot token")
				}
				var req struct {
					ChatID string         `json:"chat_id"`
					Link   map[string]any `json:"link"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				if req.ChatID != testChatID || req.Link["link_type"] != "trusts" {
					t.Errorf("request=%+v", req)
				}
				if tc.protected {
					if req.Link["access_code"] != "  private  " || req.Link["link_ttl"] != float64(3600) {
						t.Errorf("wrong settings")
					}
				} else if req.Link["access_code"] != nil || req.Link["link_ttl"] != nil {
					t.Error("expected null settings")
				}
				req.Link["url"] = cliInviteURL
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "result": req.Link})
			}))
			defer srv.Close()
			cfg := writeTestConfig(t, fmt.Sprintf(`bots:
  father-bot:
    host: %s
    id: %s
    token: explicit-token
  alerts-bot:
    host: %s
    id: %s
    token: bound-token
chats:
  alerts:
    id: %s
    bot: alerts-bot
cache:
  type: none
`, srv.URL, testFatherID, srv.URL, testAlertsBotID, testChatID))
			if tc.env {
				t.Setenv("EXPRESS_BOTX_TOKEN", "env-token")
			}
			args := []string{"chats", "create-link", "--config", cfg, "--chat-id", "alerts", "--link-type", "trusts"}
			if tc.env {
				args = append(args, "--bot", "alerts-bot")
			}
			if tc.format != "" {
				args = append(args, "--format", tc.format)
			}
			if tc.bot != "" {
				args = append(args, "--bot", tc.bot)
			}
			if tc.protected {
				args = append(args, "--password", "  private  ", "--ttl", "3600")
			}
			deps, out, _ := testDeps()
			if err := Run(args, deps); err != nil {
				t.Fatal(err)
			}
			if calls != 1 {
				t.Fatalf("calls=%d", calls)
			}
			if tc.format == "json" {
				var got map[string]any
				if err := json.Unmarshal(out.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if got["chat_id"] != testChatID || got["url"] != cliInviteURL || got["link_type"] != "trusts" || got["link_ttl"] != float64(3600) || len(got) != 4 {
					t.Fatalf("unexpected JSON: %s", out.String())
				}
			} else if out.String() != cliInviteURL+"\n" {
				t.Fatalf("stdout=%q", out.String())
			}
		})
	}
}

func TestChatsCreateLink_InvalidBeforeAuth(t *testing.T) {
	isolateInviteCLI(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer srv.Close()
	cfg := writeSecretConfig(t, srv.URL)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing chat", []string{"--link-type", "trusts"}},
		{"missing type", []string{"--chat-id", testChatID}},
		{"bad UUID", []string{"--chat-id", "bad-chat", "--link-type", "trusts"}},
		{"bad type", []string{"--chat-id", testChatID, "--link-type", "invalid"}},
		{"zero", []string{"--chat-id", testChatID, "--link-type", "trusts", "--ttl", "0"}},
		{"negative", []string{"--chat-id", testChatID, "--link-type", "trusts", "--ttl", "-1"}},
		{"fraction", []string{"--chat-id", testChatID, "--link-type", "trusts", "--ttl", "1.5"}},
		{"overflow", []string{"--chat-id", testChatID, "--link-type", "trusts", "--ttl", "9223372036854775808"}},
		{"empty ttl", []string{"--chat-id", testChatID, "--link-type", "trusts", "--ttl", ""}},
		{"positionals", []string{"extra", "--chat-id", testChatID, "--link-type", "trusts"}},
		{"format", []string{"--chat-id", testChatID, "--link-type", "trusts", "--format", "yaml"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deps, out, _ := testDeps()
			err := runChatsCreateLink(append([]string{"--config", cfg}, tc.args...), deps)
			if err == nil || out.Len() != 0 || calls.Load() != 0 {
				t.Fatalf("err=%v stdout=%q calls=%d", err, out.String(), calls.Load())
			}
		})
	}
	deps, _, help := testDeps()
	if err := Run([]string{"chats", "create-link", "--help"}, deps); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(help.String(), "administrator") || !strings.Contains(help.String(), "--link-type") {
		t.Fatalf("missing help: %s", help.String())
	}
}

func TestChatsCreateLink_ErrorsAndRefresh(t *testing.T) {
	for _, tc := range []struct {
		name         string
		code         int
		reason, want string
		secret       bool
		tokenCode    int
	}{
		{name: "403", code: 403, reason: "no_permission_for_operation", want: "administrator"},
		{name: "404", code: 404, reason: "chat_not_found", want: "chat not found"},
		{name: "fixed token", code: 401, want: "authentication failed"},
		{name: "unknown", code: 500, want: "outcome_unknown"},
		{name: "token 404", secret: true, tokenCode: 404, want: "authentication failed"},
		{name: "token 403", secret: true, tokenCode: 403, want: "authentication failed"},
		{name: "refresh", secret: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateInviteCLI(t)
			auth, posts := 0, 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/token") {
					auth++
					if tc.tokenCode != 0 {
						w.WriteHeader(tc.tokenCode)
						_, _ = io.WriteString(w, `{"reason":"chat_not_found"}`)
						return
					}
					_, _ = fmt.Fprintf(w, `{"status":"ok","result":"token-%d"}`, auth)
					return
				}
				posts++
				if tc.secret && auth < 2 {
					w.WriteHeader(401)
					return
				}
				if tc.code != 0 {
					w.WriteHeader(tc.code)
					_, _ = fmt.Fprintf(w, `{"status":"error","reason":%q}`, tc.reason)
					return
				}
				_, _ = fmt.Fprintf(w, `{"status":"ok","result":{"url":%q,"link_type":"trusts","access_code":null,"link_ttl":null}}`, cliInviteURL)
			}))
			defer srv.Close()
			cfg := writeSecretConfig(t, srv.URL)
			args := []string{"--config", cfg, "--chat-id", testChatID, "--link-type", "trusts"}
			if !tc.secret {
				args = append(args, "--token", "fixed-token")
			}
			deps, out, _ := testDeps()
			err := runChatsCreateLink(args, deps)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 {
					t.Fatalf("err=%v stdout=%q", err, out.String())
				}
			} else if err != nil || out.String() != cliInviteURL+"\n" {
				t.Fatalf("err=%v stdout=%q", err, out.String())
			}
			expected := 1
			if tc.secret && tc.tokenCode == 0 {
				expected = 2
			}
			if tc.tokenCode != 0 {
				expected = 0
			}
			if posts != expected {
				t.Fatalf("posts=%d want=%d", posts, expected)
			}
		})
	}
}

func TestChatsCreateLink_LostResponseAndTimeout(t *testing.T) {
	for _, name := range []string{"lost response", "timeout"} {
		t.Run(name, func(t *testing.T) {
			isolateInviteCLI(t)
			var posts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				posts.Add(1)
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
			cfg := writeTestConfig(t, fmt.Sprintf(`bots:
  admin:
    host: %s
    id: %s
    token: fixed-token
    timeout: 1
cache:
  type: none
`, srv.URL, testFatherID))
			deps, out, _ := testDeps()
			err := Run([]string{"chats", "create-link", "--config", cfg, "--chat-id", testChatID, "--link-type", "trusts"}, deps)
			if err == nil || !strings.Contains(err.Error(), "outcome_unknown") || out.Len() != 0 || posts.Load() != 1 {
				t.Fatalf("err=%v stdout=%q posts=%d", err, out.String(), posts.Load())
			}
		})
	}
}

func TestChatsCreateLink_PasswordIsNotVerbosity(t *testing.T) {
	for _, password := range []string{"-v", "-vv", "-vvv", "--password", "", "--format=json"} {
		t.Run("password="+password, func(t *testing.T) {
			isolateInviteCLI(t)
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				var req struct {
					Link map[string]any `json:"link"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				got, _ := req.Link["access_code"].(string)
				if got != password {
					t.Errorf("password changed: got %q, want %q", got, password)
				}
				req.Link["url"] = cliInviteURL
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "result": req.Link})
			}))
			defer srv.Close()
			cfg := writeTestConfig(t, fmt.Sprintf("bots:\n  admin:\n    host: %s\n    id: %s\n    token: fixed-token\ncache:\n  type: none\n", srv.URL, testFatherID))
			deps, out, _ := testDeps()
			args := []string{"chats", "create-link", "--config", cfg, "--chat-id", testChatID, "--link-type", "trusts", "--password", password, "--format=json"}
			if err := Run(args, deps); err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("not JSON: %s", out.String())
			}
			if got["url"] != cliInviteURL || calls != 1 {
				t.Fatalf("result=%v calls=%d", got, calls)
			}
		})
	}
}

func TestChatsCreateLink_VerbosityPositions(t *testing.T) {
	for _, tc := range []struct {
		name      string
		prefix    []string
		separator bool
	}{
		{name: "leading", prefix: []string{"-v", "chats", "create-link"}},
		{name: "between nouns", prefix: []string{"chats", "-vv", "create-link"}},
		{name: "after separator is positional", prefix: []string{"chats", "create-link"}, separator: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateInviteCLI(t)
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				var req struct {
					Link map[string]any `json:"link"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				if req.Link["access_code"] != "-vvv" {
					t.Error("password changed")
				}
				req.Link["url"] = cliInviteURL
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "result": req.Link})
			}))
			defer srv.Close()
			cfg := writeTestConfig(t, fmt.Sprintf("bots:\n  admin:\n    host: %s\n    id: %s\n    token: fixed-token\ncache:\n  type: none\n", srv.URL, testFatherID))
			args := append(append([]string(nil), tc.prefix...), "--config", cfg, "--chat-id", testChatID, "--link-type", "trusts", "--password", "-vvv", "--format=json")
			if tc.separator {
				args = append(args, "--", "-v")
			}
			deps, out, _ := testDeps()
			err := Run(args, deps)
			if tc.separator {
				if err == nil || calls != 0 {
					t.Fatalf("positionals were accepted: err=%v calls=%d", err, calls)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var result map[string]any
			if json.Unmarshal(out.Bytes(), &result) != nil || result["url"] != cliInviteURL || calls != 1 {
				t.Fatalf("wrong output: %s", out.String())
			}
		})
	}
}

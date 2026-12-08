package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNormalizeOrigin(t *testing.T) {
	for _, tc := range []struct{ in, want string }{{"http://127.0.0.1:8080/one/", "http://127.0.0.1:8080"}, {"https://one.example/maurice", "https://one.example"}, {"https://One.Example", "https://one.example"}, {"http://[::1]/one", "http://[::1]"}} {
		got, err := normalizeOrigin(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("%q -> %q, %v", tc.in, got, err)
		}
	}
	for _, in := range []string{"http://example.com", "https://u:p@example.com", "https://example.com/?x=1", "https://example.com/other", "ftp://example.com"} {
		if _, err := normalizeOrigin(in); err == nil {
			t.Fatalf("accepted %q", in)
		}
	}
}

func TestNativePluginDataKeepsEachClientInItsHostProfile(t *testing.T) {
	root := privateTestDir(t)
	t.Setenv("MAURICE_CONNECTOR_STATE_ROOT", "")
	t.Setenv("PLUGIN_DATA", filepath.Join(root, "codex-profile"))
	t.Setenv("CLAUDE_PLUGIN_DATA", filepath.Join(root, "claude-profile"))
	for _, client := range []string{"codex", "claude-code"} {
		dir, err := resolveStateDir(client, "")
		profile := "codex-profile"
		if client == "claude-code" {
			profile = "claude-profile"
		}
		if err != nil || dir != filepath.Join(root, profile, "connector", client) {
			t.Fatalf("native %s state: %q, %v", client, dir, err)
		}
	}
}

func TestPairingRejectsCodesThatCannotBeShownOrEntered(t *testing.T) {
	for _, code := range []string{"ABCD", "ABCD12345", "ABCD123\n", "abcd1234"} {
		t.Run(fmt.Sprintf("%q", code), func(t *testing.T) {
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{"schema": "agentmaurice.assistant_pairing/v1", "request_id": strings.Repeat("A", 43), "user_code": code, "verification_uri": server.URL + "/one/#/assistant-pairing/" + strings.Repeat("A", 43), "expires_at": time.Now().Add(time.Minute).UTC().Format(time.RFC3339), "interval_seconds": 1, "one_origin": server.URL})
			}))
			defer server.Close()
			c := &connector{client: "codex", stateDir: privateTestDir(t)}
			if _, err := c.connect(server.URL); err == nil || err.Error() != "invalid_pairing_user_code" {
				t.Fatalf("unsafe code accepted: %v", err)
			}
		})
	}
}

func TestDisconnectedStatusRemembersOnlyTheExplicitTarget(t *testing.T) {
	c := &connector{client: "codex", stateDir: privateTestDir(t), st: state{Version: stateVersion, Client: "codex", Origin: "https://one.example", OneName: "One qualification"}}
	if err := c.saveLocked(); err != nil {
		t.Fatal(err)
	}
	status := c.status()
	if status["status"] != "disconnected" || status["one_origin"] != "https://one.example" || status["one_name"] != "One qualification" {
		t.Fatalf("remembered target lost: %#v", status)
	}
	if _, ok := status["verification_uri"]; ok {
		t.Fatal("disconnected state reused old consent")
	}
	c.st.RequestID = "expired-request"
	c.st.PendingUntil = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if err := c.saveLocked(); err != nil {
		t.Fatal(err)
	}
	if c.status()["status"] != "expired" {
		t.Fatal("expired request reported pending")
	}
}

func TestEndpointCannotCrossOrigin(t *testing.T) {
	if err := validateEndpoint("https://other.example/mcp", "https://one.example"); err == nil {
		t.Fatal("accepted remote endpoint from another origin")
	}
	if err := validateEndpoint("http://127.0.0.1:9001/mcp", "http://127.0.0.1:9000"); err != nil {
		t.Fatalf("rejected loopback relay: %v", err)
	}
	if err := validateEndpoint("http://example.com/mcp", "http://example.com"); err == nil {
		t.Fatal("accepted non-loopback HTTP endpoint")
	}
}

func TestPairingAndSinglePoll(t *testing.T) {
	dir := privateTestDir(t)
	_ = os.Chmod(dir, 0700)
	polls := 0
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/one/api/assistant-pairing/start" {
			w.Header().Set("Content-Type", "application/json")
			expires := time.Now().Add(5 * time.Minute).UTC().Format(time.RFC3339)
			_ = json.NewEncoder(w).Encode(map[string]any{"schema": "agentmaurice.assistant_pairing/v1", "request_id": strings.Repeat("A", 43), "user_code": "AB-_1234", "verification_uri": s.URL + "/one/#/assistant-pairing/" + strings.Repeat("A", 43) + "", "expires_at": expires, "interval_seconds": 1, "one_origin": s.URL})
			return
		}
		if r.URL.Path == "/one/api/assistant-pairing/poll" {
			polls++
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "connected", "schema": "agentmaurice.assistant_pairing/v1", "token": "secret", "endpoint": s.URL + "/mcp/maurice", "grant_id": "g1", "expires_at": "2099-01-01T00:00:00Z"})
			return
		}
		if r.URL.Path == "/mcp/maurice" {
			var q rpcRequest
			_ = json.NewDecoder(r.Body).Decode(&q)
			w.Header().Set("Content-Type", "application/json")
			switch q.Method {
			case "initialize":
				_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]any{"protocolVersion": "2025-06-18"}})
			case "tools/list":
				_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]any{"tools": []any{map[string]any{"name": "maurice.search", "inputSchema": map[string]any{"type": "object"}}, map[string]any{"name": "maurice.explain", "inputSchema": map[string]any{"type": "object"}}, map[string]any{"name": "maurice.execute", "inputSchema": map[string]any{"type": "object"}}}}})
			case "tools/call":
				_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]any{"content": []any{}, "structuredContent": map[string]any{"results": []any{}}}})
			}
			return
		}
		http.NotFound(w, r)
	}))
	defer s.Close()
	c := &connector{client: "codex", stateDir: dir, st: state{Version: stateVersion, Client: "codex"}}
	if _, err := c.connect(s.URL + "/one"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.check(); err != nil {
		t.Fatal(err)
	}
	if polls != 1 {
		t.Fatalf("polls=%d", polls)
	}
	if _, err := c.check(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "codex.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) == "" || string(b) == "\n" {
		t.Fatal("empty state")
	}
}

func TestNotificationAndToolCallEnvelope(t *testing.T) {
	c := &connector{client: "codex", st: state{Version: stateVersion, Client: "codex"}}
	v, err := c.call("tools/call", json.RawMessage(`{"name":"maurice.connection_status","arguments":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	obj := v.(map[string]any)
	if _, ok := obj["content"]; !ok {
		t.Fatalf("missing content: %#v", obj)
	}
	if _, ok := obj["structuredContent"]; !ok {
		t.Fatalf("missing structuredContent: %#v", obj)
	}
}

func TestSSEData(t *testing.T) {
	b := sseData([]byte(": keepalive\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{}}\n\n"))
	if string(b) != `{"jsonrpc":"2.0","id":1,"result":{}}` {
		t.Fatalf("SSE payload: %s", b)
	}
}

func TestStatePermissions(t *testing.T) {
	dir := privateTestDir(t)
	c := &connector{client: "codex", stateDir: dir, st: state{Version: stateVersion, Client: "codex", Token: "x"}}
	if err := c.saveLocked(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "codex.json"))
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) || checkPrivate(filepath.Join(dir, "codex.json"), info) != nil {
		t.Fatalf("state mode: %v %v", info.Mode(), err)
	}
}

func TestRemoteToolRelayAndSecurityValidation(t *testing.T) {
	dir := privateTestDir(t)
	var called []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.Method {
		case "initialize":
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]any{"protocolVersion": "2025-06-18"}})
		case "tools/list":
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]any{"tools": []any{
				map[string]any{"name": "maurice.search", "inputSchema": map[string]any{"type": "object"}},
				map[string]any{"name": "maurice.explain", "inputSchema": map[string]any{"type": "object"}},
				map[string]any{"name": "maurice.execute", "inputSchema": map[string]any{"type": "object"}},
				map[string]any{"name": "maurice.peer_workflows", "inputSchema": map[string]any{"type": "object"}},
				map[string]any{"name": "maurice.peer_workflow_call", "inputSchema": map[string]any{"type": "object"}},
				map[string]any{"name": "maurice.peer_workflow_status", "inputSchema": map[string]any{"type": "object"}},
			}}})
		case "tools/call":
			var p struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(q.Params, &p)
			called = append(called, p.Name)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      q.ID,
				"result": map[string]any{
					"content":           []any{map[string]any{"type": "text", "text": `{"tool":"` + p.Name + `"}`}},
					"structuredContent": map[string]any{"tool": p.Name},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	c := &connector{
		client:   "codex",
		stateDir: dir,
		st: state{
			Version:   stateVersion,
			Client:    "codex",
			Origin:    server.URL,
			Endpoint:  server.URL + "/mcp/maurice",
			GrantID:   "g1",
			Token:     "secret-token",
			ExpiresAt: "2099-01-01T00:00:00Z",
		},
	}
	if err := c.saveLocked(); err != nil {
		t.Fatal(err)
	}

	// proveConnection must accept the 3 core tools plus peer_workflow extension tools.
	if _, err := c.check(); err != nil {
		t.Fatalf("proveConnection failed with extended catalog: %v", err)
	}

	// Every core and peer_workflow tool must be relayed without double-wrapping.
	wantTools := []string{
		"maurice.search",
		"maurice.explain",
		"maurice.execute",
		"maurice.peer_workflows",
		"maurice.peer_workflow_call",
		"maurice.peer_workflow_status",
	}
	called = nil
	for _, name := range wantTools {
		raw, _ := json.Marshal(map[string]any{"name": name, "arguments": map[string]any{}})
		res, err := c.call("tools/call", raw)
		if err != nil {
			t.Fatalf("tools/call %s returned rpc error: %v", name, err)
		}
		obj, ok := res.(map[string]any)
		if !ok {
			t.Fatalf("tools/call %s unexpected type: %T", name, res)
		}
		if isErr, _ := obj["isError"].(bool); isErr {
			t.Fatalf("tools/call %s returned tool error: %#v", name, obj)
		}
		sc, ok := obj["structuredContent"].(map[string]any)
		if !ok || sc["tool"] != name {
			t.Fatalf("tools/call %s unexpected structuredContent (possible double-wrap): %#v", name, obj)
		}
	}
	if len(called) != len(wantTools) {
		t.Fatalf("expected %d remote calls, got %d (%v)", len(wantTools), len(called), called)
	}

	// Out-of-scope and malformed tool names must be rejected locally without hitting the server.
	called = nil
	for _, bad := range []string{
		"evil.tool",
		"other.peer_workflows",
		"maurice.",
		"maurice.search/../etc",
		"maurice.foo..bar",
		"maurice.UPPER",
		"maurice.bad name",
	} {
		if _, err := c.toolCall(bad, json.RawMessage(`{}`)); err == nil || err.Error() != "tool_not_found" {
			t.Fatalf("expected tool_not_found for %q, got %v", bad, err)
		}
	}
	if _, err := c.toolCall("", json.RawMessage(`{}`)); err == nil || err.Error() != "tool_not_found" {
		t.Fatalf("expected tool_not_found for empty tool name, got %v", err)
	}
	if len(called) != 0 {
		t.Fatalf("rejected tools triggered remote calls: %v", called)
	}
}

func TestProveConnectionRejectsDisallowedRemoteToolNames(t *testing.T) {
	for _, badName := range []string{"evil.tool", "maurice.connect"} {
		t.Run(badName, func(t *testing.T) {
			dir := privateTestDir(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var q rpcRequest
				_ = json.NewDecoder(r.Body).Decode(&q)
				w.Header().Set("Content-Type", "application/json")
				switch q.Method {
				case "initialize":
					_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]any{"protocolVersion": "2025-06-18"}})
				case "tools/list":
					_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": map[string]any{"tools": []any{
						map[string]any{"name": "maurice.search", "inputSchema": map[string]any{"type": "object"}},
						map[string]any{"name": "maurice.explain", "inputSchema": map[string]any{"type": "object"}},
						map[string]any{"name": "maurice.execute", "inputSchema": map[string]any{"type": "object"}},
						map[string]any{"name": badName, "inputSchema": map[string]any{"type": "object"}},
					}}})
				}
			}))
			defer server.Close()

			c := &connector{
				client:   "codex",
				stateDir: dir,
				st: state{
					Version:   stateVersion,
					Client:    "codex",
					Origin:    server.URL,
					Endpoint:  server.URL + "/mcp/maurice",
					GrantID:   "g1",
					Token:     "secret-token",
					ExpiresAt: "2099-01-01T00:00:00Z",
				},
			}
			if err := c.saveLocked(); err != nil {
				t.Fatal(err)
			}
			if _, err := c.check(); err == nil || err.Error() != "invalid_remote_tools_catalog" {
				t.Fatalf("expected invalid_remote_tools_catalog for %q, got %v", badName, err)
			}
		})
	}
}

func privateTestDir(t *testing.T) string {
	t.Helper()
	dir, err := resolveStateDir("codex", filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

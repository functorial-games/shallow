package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const (
	handoffRoute           = "handoff-demo"
	matchmakerReplyPrefix  = "Yente (mock matchmaker):"
	matchReplyPrefix       = "Rowan (fictional match):"
	fictionalPrivateMarker = "synthetic-private-note-8189"
)

func handoffTestServer(t *testing.T, core *CoreBridge) (*httptest.Server, *http.Client) {
	t.Helper()
	fixture, err := os.Open("routes.synthetic.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer fixture.Close()
	routes, err := loadRoutes(fixture)
	if err != nil {
		t.Fatal(err)
	}
	other, ok := routes[handoffRoute]
	if !ok {
		t.Fatalf("fixture is missing %s", handoffRoute)
	}
	other.Name = "other-handoff"
	other.Session = "other-handoff-session"
	routes[other.Name] = other
	gateway := newGateway(routes, "test-only-private-token")
	gateway.Core = core
	server := httptest.NewUnstartedServer(gateway)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, server.Client()
}

func TestMockHandoffInFastChat(t *testing.T) {
	formats := []struct {
		path, requestField, deltaField, completionMarker string
	}{
		{"chat/completions", "messages", "content", `"finish_reason":"stop"`},
		{"responses", "input", "delta", `"type":"response.completed"`},
	}
	for _, format := range formats {
		t.Run(format.path, func(t *testing.T) {
			server, client := handoffTestServer(t, nil)
			exchange := func(text, speaker string) string {
				t.Helper()
				body, err := json.Marshal(map[string]any{
					"model":  "yente-mock",
					"stream": true,
					format.requestField: []message{
						{Role: "user", Content: "/introduce"},
						{Role: "assistant", Content: "Earlier reply: " + fictionalPrivateMarker},
						{Role: "user", Content: text},
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				url := server.URL + "/v1/" + format.path + "/" + handoffRoute
				res, output := request(t, client, url, "application/json", string(body), "")
				if res.StatusCode != http.StatusOK || res.ProtoMajor != 2 || res.Header.Get("Content-Type") != "text/event-stream" ||
					!strings.Contains(output, `"`+format.deltaField+`":"`+speaker) ||
					!strings.Contains(output, format.completionMarker) || !strings.HasSuffix(output, "data: [DONE]\n\n") ||
					strings.Contains(output, fictionalPrivateMarker) {
					t.Fatalf("%q should stream a reply from %s over HTTP/2, got %s %d %s", text, speaker, res.Proto, res.StatusCode, output)
				}
				return output
			}

			exchange("What does /introduce do?", matchmakerReplyPrefix)
			exchange("Hello", matchmakerReplyPrefix)
			if reply := exchange("  /introduce  ", matchmakerReplyPrefix); !strings.Contains(reply, "Rowan") {
				t.Fatalf("introduction did not name Rowan: %s", reply)
			}
			exchange(fictionalPrivateMarker, matchReplyPrefix)
			exchange("/back", matchmakerReplyPrefix)
			exchange("Hello again", matchmakerReplyPrefix)
		})
	}
}

func TestMockHandoffSharesActiveSpeakerAndPreservesRetryReceipts(t *testing.T) {
	// The demo works alongside a configured core without invoking that core.
	server, client := handoffTestServer(t, &CoreBridge{})
	exchange := func(channel, route, event, messageText, speaker string, replayed bool) string {
		t.Helper()
		contentType, body := "text/plain", messageText
		if channel == "sms" {
			contentType = "application/json"
			payload, err := json.Marshal(smsRequest{Sender: "fictional-sender", MessageID: event, Text: messageText})
			if err != nil {
				t.Fatal(err)
			}
			body, event = string(payload), ""
		}
		res, output := request(t, client, server.URL+"/v1/"+channel+"/"+route, contentType, body, event)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s %q returned %d: %s", channel, messageText, res.StatusCode, output)
		}
		var reply transportReply
		if err := json.Unmarshal([]byte(output), &reply); err != nil {
			t.Fatal(err)
		}
		if reply.Route != route || reply.Channel != channel || reply.Replayed != replayed ||
			!strings.HasPrefix(reply.Reply, speaker) || strings.Contains(reply.Reply, fictionalPrivateMarker) {
			t.Fatalf("%s %q expected %s replayed=%v, got %+v", channel, messageText, speaker, replayed, reply)
		}
		return reply.Reply
	}

	intro := exchange("sms", handoffRoute, "sms-intro", " /introduce ", matchmakerReplyPrefix, false)
	exchange("cli", handoffRoute, "cli-match", fictionalPrivateMarker, matchReplyPrefix, false)
	exchange("cli", "other-handoff", "cli-match", "Hello from the other route", matchmakerReplyPrefix, false)
	back := exchange("cli", handoffRoute, "cli-back", " /back ", matchmakerReplyPrefix, false)
	if replay := exchange("sms", handoffRoute, "sms-intro", " /introduce ", matchmakerReplyPrefix, true); replay != intro {
		t.Fatalf("introduction retry changed wording: %q", replay)
	}
	res, body := request(t, client, server.URL+"/v1/cli/"+handoffRoute, "text/plain", "/introduce", "cli-back")
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("changed command under old event ID returned %d: %s", res.StatusCode, body)
	}
	exchange("cli", handoffRoute, "cli-after-back", "Hello again", matchmakerReplyPrefix, false)

	exchange("sms", handoffRoute, "sms-reintro", "/introduce", matchmakerReplyPrefix, false)
	if replay := exchange("cli", handoffRoute, "cli-back", " /back ", matchmakerReplyPrefix, true); replay != back {
		t.Fatalf("return retry changed wording: %q", replay)
	}
	exchange("sms", handoffRoute, "sms-match", "Hello, Rowan", matchReplyPrefix, false)
}

func TestTokenScopedHandoffStaysOutsideJournal(t *testing.T) {
	route := Route{Name: handoffRoute, Role: handoffRole, Actor: "demo-user", Session: "demo"}
	g := newGateway(map[string]Route{handoffRoute: route}, "")
	g.Core = &CoreBridge{} // No executable. Accidental journal dispatch must fail.
	g.RouteTokens = map[string]string{handoffRoute: "handoff-only-fictional-token"}
	send := func(path, mime, body, token string, status int, speaker string) {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/v1/"+path+"/"+handoffRoute, strings.NewReader(body))
		request.Header.Set("Content-Type", mime)
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("X-Yente-Event-ID", "demo-1")
		response := httptest.NewRecorder()
		g.ServeHTTP(response, request)
		if response.Code != status || !strings.Contains(response.Body.String(), speaker) {
			t.Fatalf("%s: %d %s", path, response.Code, response.Body.String())
		}
	}
	token := g.RouteTokens[handoffRoute]
	send("cli", "text/plain", "/introduce", "other-fictional-token", http.StatusUnauthorized, "unauthorized")
	send("chat/completions", "application/json", `{"model":"yente-mock","stream":true,"messages":[{"role":"user","content":"hi"}]}`, token, 200, matchmakerReplyPrefix)
	send("sms", "application/json", `{"sender":"demo-user","message_id":"sms-demo","text":"/introduce"}`, token, 200, matchmakerReplyPrefix)
	send("responses", "application/json", `{"model":"yente-mock","stream":true,"input":[{"role":"user","content":"hi"}]}`, token, 200, matchReplyPrefix)
	send("cli", "text/plain", "/back", token, 200, matchmakerReplyPrefix)
}

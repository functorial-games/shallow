package main

import (
 "context"
 "encoding/json"
 "io"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

type recordedWireReply struct {
	http.Header
	body string
}

// Read the command from the same text a user sees, without consulting request
// headers, the core journal, or any previously saved client-side event ID.
func (r recordedWireReply) command(t *testing.T) string {
	t.Helper()
	var text string
	if strings.HasPrefix(r.body, "data: ") {
		first, _, _ := strings.Cut(strings.TrimPrefix(r.body, "data: "), "\n")
		var frame struct {
			Choices []struct{ Delta message }
			Delta   string
		}
		if err := json.Unmarshal([]byte(first), &frame); err != nil {
			t.Fatal(err)
		}
		text = frame.Delta
		if len(frame.Choices) == 1 {
			text = frame.Choices[0].Delta.Content
		}
	} else {
		var reply transportReply
		if err := json.Unmarshal([]byte(r.body), &reply); err != nil {
			t.Fatal(err)
		}
		text = reply.Reply
	}
	_, command, found := strings.Cut(text, "\n")
	id, valid := strings.CutPrefix(command, "/recorded ")
	if !found || !valid || !validID(id) {
		t.Fatalf("missing clean recorded command in %q", text)
	}
	return command
}

// Requires YENTE_CORE_BINARY and YENTE_CORE_MATERIALS in hosted CI.
// All replies are recorded and all participants are fictional.
func TestRealCoreRecordedGatewayAcrossTransports(t *testing.T) {
 binary, materials := os.Getenv("YENTE_CORE_BINARY"), os.Getenv("YENTE_CORE_MATERIALS")
 if binary == "" || materials == "" { t.Skip("requires compiled Idriç core") }
 root := t.TempDir()
 routes, err := loadRoutes(strings.NewReader(sampleRoutes))
 if err != nil { t.Fatal(err) }
 seed, err := filepath.Abs("fixtures/core-seed.tsv")
 if err != nil { t.Fatal(err) }
 f, err := os.Open("fixtures/recorded-plans.synthetic.tsv")
 if err != nil { t.Fatal(err) }
 plans, err := loadRecordedPlans(f, routes)
 _ = f.Close()
 if err != nil { t.Fatal(err) }
 const tokenA = "fictional-first-participant-token"
 const tokenB = "fictional-second-participant-token"
 start := func(seedJournal bool) *httptest.Server {
   t.Helper()
   bridge, err := newCoreBridge(binary, root, materials)
   if err != nil { t.Fatal(err) }
   if seedJournal {
      output, err := bridge.run(context.Background(), "script", root, materials, seed)
      if err != nil || strings.Contains(output, "ERR\t") { t.Fatalf("core seed: %v %q", err, output) }
   }
   bridge.RecordedPlans = plans
   gateway := newGateway(routes, "")
   gateway.Core = bridge
   gateway.RouteTokens = map[string]string{"partner-a":tokenA,"partner-b":tokenB}
   server := httptest.NewUnstartedServer(gateway)
   server.EnableHTTP2 = true
   server.StartTLS()
   t.Cleanup(server.Close)
   return server
 }
 server := start(true)
 jsonBody := func(value any) string {
    t.Helper()
    bytes, err := json.Marshal(value)
    if err != nil { t.Fatal(err) }
    return string(bytes)
 }
 send := func(path, token, contentType, eventID, body string, want int, contains string) recordedWireReply {
    t.Helper()
    req, err := http.NewRequest(http.MethodPost, server.URL+path, strings.NewReader(body))
    if err != nil { t.Fatal(err) }
    req.Header.Set("Authorization", "Bearer "+token)
    req.Header.Set("Content-Type", contentType)
    if eventID != "" {req.Header.Set("X-Yente-Event-ID", eventID)}
    response, err := server.Client().Do(req)
    if err != nil { t.Fatal(err) }
    defer response.Body.Close()
    data, err := io.ReadAll(response.Body)
    if err != nil || response.ProtoMajor != 2 || response.StatusCode != want || !strings.Contains(string(data),contains) {
       t.Fatalf("%s: HTTP %s %d %q; want %d and %q (%v)", path, response.Proto, response.StatusCode, data, want, contains, err)
    }
    if want != 200 && (strings.Contains(string(data), "data: [DONE]") || strings.Contains(response.Header.Get("Content-Type"), "event-stream")) {
       t.Fatal("refused operation emitted a successful SSE stream")
    }
    return recordedWireReply{response.Header, string(data)}
 }
 const chat = "/v1/chat/completions/partner-a"
 const responses = "/v1/responses/partner-a"
 const sms = "/v1/sms/partner-b"
 const cli = "/v1/cli/partner-a"
 chatInput := jsonBody(chatRequest{Model:mockModel,Stream:true,Messages:[]message{{Role:"user",Content:"/wish I want to visit next weekend."}}})
 command := send(chat,tokenA,"application/json","input-a",chatInput,200,"1 current attributed account").command(t)
 recorded := jsonBody(responsesRequest{Model:mockModel,Stream:true,Input:[]message{{Role:"user",Content:command}}})
 journalPath := filepath.Join(root,"journal.tsv")
 prior, err := os.ReadFile(journalPath)
 if err != nil { t.Fatal(err) }
 send(responses,tokenB,"application/json","",recorded,401,"unauthorized")
 send(cli,tokenA,"text/plain","",command,422,"Idriç refused")
 after, err := os.ReadFile(journalPath)
 if err != nil || string(after)!=string(prior) {t.Fatal("unauthorized mutation",err)}
 if header:=send(responses,tokenA,"application/json","",recorded,200,"I will not treat that account as an agreement"); header.Get("X-Yente-Replayed")!="false" {t.Fatal("first response marked replay")}
 committed, err := os.ReadFile(journalPath)
 if err != nil || strings.Count(string(committed),"\nadmit-answer\t")!=1 {t.Fatal("missing first admitted answer",err)}
 if header:=send(responses,tokenA,"application/json","",recorded,200,"I will not treat that account as an agreement"); header.Get("X-Yente-Replayed")!="true" {t.Fatal("answer recovery not replayed")}
 replayed, err := os.ReadFile(journalPath)
 if err != nil || string(replayed)!=string(committed) {t.Fatal("recovery mutated journal",err)}
 send("/v1/responses/partner-b",tokenB,"application/json","",recorded,422,"Idriç refused")
 send(sms,tokenB,"application/json","",jsonBody(smsRequest{Sender:"mira",MessageID:"unused",Text:command}),422,"Idriç refused")
 verified, err := os.ReadFile(journalPath)
 if err != nil || string(verified)!=string(committed) {t.Fatal("cross-session negative control mutated journal",err)}
 smsCommand := send(sms,tokenB,"application/json","",jsonBody(smsRequest{Sender:"mira",MessageID:"sms-input",Text:"/report I need a quiet evening."}),200,"1 current attributed account").command(t)
 send(sms,tokenB,"application/json","",jsonBody(smsRequest{Sender:"mira",MessageID:"sms-reply",Text:smsCommand}),200,"Your account remains yours")
 committed, err = os.ReadFile(journalPath)
 if err != nil || strings.Count(string(committed),"\nadmit-answer\t")!=2 {t.Fatal("missing SMS admitted answer",err)}
 server.Close()
 server = start(false)
 if header:=send(responses,tokenA,"application/json","",recorded,200,"I will not treat that account as an agreement"); header.Get("X-Yente-Replayed")!="true" {t.Fatal("restart recovery failed")}
 changedInput := jsonBody(chatRequest{Model:mockModel,Stream:true,Messages:[]message{{Role:"user",Content:"/wish A different assertion"}}})
 send(chat,tokenA,"application/json","input-a",changedInput,409,"Idriç rejected")
 cliCommand := send(cli,tokenA,"text/plain","fix-a","/correct lio-private-e1 wish I meant another weekend",200,"latest lio-private-e2").command(t)
 send(cli,tokenA,"text/plain","",cliCommand,200,"I will not treat that account as an agreement")
 // A retry after a later correction must still identify the original input.
 retry := jsonBody(responsesRequest{Model:mockModel,Stream:true,Input:[]message{{Role:"user",Content:"/wish I want to visit next weekend."}}})
 ack := send(responses,tokenA,"application/json","input-a",retry,200,"latest lio-private-e2")
 if ack.Get("X-Yente-Replayed")!="true" || ack.command(t)!=command {t.Fatal("retry lost its original command")}
 send(responses,tokenA,"application/json","",recorded,403,"Idriç refused")
 send(cli,tokenA,"text/plain","off","/withdraw-consent",200,"permission withdrawn")
 if ack := send(chat,tokenA,"application/json","input-a",chatInput,200,"permission withdrawn"); strings.Contains(ack.body,"/recorded ") {t.Fatal("offered a command after withdrawal")}
 send(cli,tokenA,"text/plain","",cliCommand,403,"current core consent")
 send(responses,tokenA,"application/json","",recorded,403,"current core consent")
 last, err := os.ReadFile(journalPath)
 if err != nil || strings.Count(string(last),"\nadmit-answer\t")!=3 {t.Fatal("unexpected duplicate answer",err)}
}

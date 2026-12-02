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
 send := func(path, token, contentType, eventID, body string, want int, contains string) http.Header {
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
    return response.Header
 }
 const chat = "/v1/chat/completions/partner-a"
 const responses = "/v1/responses/partner-a"
 const sms = "/v1/sms/partner-b"
 const cli = "/v1/cli/partner-a"
 chatInput := jsonBody(chatRequest{Model:mockModel,Stream:true,Messages:[]message{{Role:"user",Content:"/wish I want to visit next weekend."}}})
 recorded := jsonBody(responsesRequest{Model:mockModel,Stream:true,Input:[]message{{Role:"user",Content:"/recorded input-a"}}})
 send(chat,tokenA,"application/json","input-a",chatInput,200,"1 current attributed account")
 journalPath := filepath.Join(root,"journal.tsv")
 prior, err := os.ReadFile(journalPath)
 if err != nil { t.Fatal(err) }
 send(responses,tokenB,"application/json","",recorded,401,"unauthorized")
 after, err := os.ReadFile(journalPath)
 if err != nil || string(after)!=string(prior) {t.Fatal("unauthorized mutation",err)}
 if header:=send(responses,tokenA,"application/json","",recorded,200,"I will not treat that account as an agreement"); header.Get("X-Yente-Replayed")!="false" {t.Fatal("first response marked replay")}
 committed, err := os.ReadFile(journalPath)
 if err != nil || strings.Count(string(committed),"\nadmit-answer\t")!=1 {t.Fatal("missing first admitted answer",err)}
 if header:=send(responses,tokenA,"application/json","",recorded,200,"I will not treat that account as an agreement"); header.Get("X-Yente-Replayed")!="true" {t.Fatal("answer recovery not replayed")}
 replayed, err := os.ReadFile(journalPath)
 if err != nil || string(replayed)!=string(committed) {t.Fatal("recovery mutated journal",err)}
 send(sms,tokenB,"application/json","",jsonBody(smsRequest{Sender:"mira",MessageID:"unused",Text:"/recorded input-a"}),422,"Idriç refused")
 verified, err := os.ReadFile(journalPath)
 if err != nil || string(verified)!=string(committed) {t.Fatal("cross-session negative control mutated journal",err)}
 send(sms,tokenB,"application/json","",jsonBody(smsRequest{Sender:"mira",MessageID:"sms-input",Text:"/report I need a quiet evening."}),200,"1 current attributed account")
 send(sms,tokenB,"application/json","",jsonBody(smsRequest{Sender:"mira",MessageID:"sms-reply",Text:"/recorded sms-input"}),200,"Your account remains yours")
 committed, err = os.ReadFile(journalPath)
 if err != nil || strings.Count(string(committed),"\nadmit-answer\t")!=2 {t.Fatal("missing SMS admitted answer",err)}
 server.Close()
 server = start(false)
 if header:=send(responses,tokenA,"application/json","",recorded,200,"I will not treat that account as an agreement"); header.Get("X-Yente-Replayed")!="true" {t.Fatal("restart recovery failed")}
 changedInput := jsonBody(chatRequest{Model:mockModel,Stream:true,Messages:[]message{{Role:"user",Content:"/wish A different assertion"}}})
 send(chat,tokenA,"application/json","input-a",changedInput,409,"Idriç rejected")
 send(cli,tokenA,"text/plain","fix-a","/correct lio-private-e1 wish I meant another weekend",200,"latest lio-private-e2")
 send(responses,tokenA,"application/json","",recorded,403,"Idriç refused")
 send(cli,tokenA,"text/plain","off","/withdraw-consent",200,"permission withdrawn")
 send(responses,tokenA,"application/json","",recorded,403,"current core consent")
 last, err := os.ReadFile(journalPath)
 if err != nil || strings.Count(string(last),"\nadmit-answer\t")!=2 {t.Fatal("unexpected duplicate answer",err)}
}

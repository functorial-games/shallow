# Yente fictional transport through the Idriç journal

This is the proposed integration of [shallow PR #12](https://github.com/functorial-games/shallow/pull/12) with the **existing** Idriç conversation core from [PR #11](https://github.com/functorial-games/shallow/pull/11), including the `ask-next` and `reply` commands in [PR #13](https://github.com/functorial-games/shallow/pull/13). It is deliberately **not** a new conversation engine and does not implement a matching model.

The `-core`, `-state-root`, `-materials` options enable stateful `/v1/cli/ROUTE` requests. Add `-fixture-tokens` to enable the same journal through both FastChat stream formats and simulated SMS. Without core options, the gateway returns the original transport acknowledgements.

## What goes into the journal

The gateway parses explicit fictional commands and supplies the server-owned route's session and actor to the original `yente-conversation script` process. It does **not** accept a caller-chosen actor, session, or disclosure recipient. Event IDs are derived from route, channel and caller event ID, and passed to the core's existing persistent `event` receipts. After each accepted command, the gateway invokes the existing `show SESSION` projection, parses the Idriç length-framed rows, and reports only a bounded, route-scoped summary. Core `ERR` records are refusals even if the process exit code is zero. The gateway serializes script and show within one instance and fails closed on missing or mismatched scoped output.

The supported single-line message bodies are:

| Message | Meaning |
| --- | --- |
| `/report TEXT`, `/wish TEXT`, `/hearsay TEXT`, `/hypothetical TEXT`, `/agreement-report TEXT` | **Explicitly** attribute the exact account to this route's fictional participant. No type is guessed. |
| `/ask` | Run the Idriç `ask-next` person-model inquiry. Return its active question ID and wording. |
| `/reply QUESTION-ID KIND TEXT` | Attribute an answer to an Idriç question (kind as above). |
| `/correct EVIDENCE-ID KIND TEXT` | Supersede the participant's own account; the core invalidates dependent interpretations/wording. |
| `/context` | Report scoped current account/interpretation counts and the latest active question, never the original account text. |
| `/withdraw-consent` | Set discussion and retention permissions to `no` in the Idriç session. Subsequent accounts are refused; the audit journal remains but the gateway withholds historical metadata. |

CLI and FastChat mutations require `X-Yente-Event-ID`. SMS mutations use `message_id` in the JSON body. Input is validated as a single clean UTF-8 command line. The gateway rejects bare chat text and refuses shared routes. Each accepted operation belongs to the session and actor in the route table.

## Stateful FastChat protocol and SMS fixtures

Pass `-fixture-tokens` a private regular file with `ROUTE<TAB>TOKEN` rows. Use a distinct token of at least 24 letters, digits, underscores, hyphens or periods for each enabled route. Send that token in `Authorization: Bearer TOKEN` on all three interfaces. Keep the file outside the checkout. A configured route without a token is inaccessible in this mode.

FastChat Chat Completions and Responses requests use the last user message as the command. Earlier history, including local system status messages and empty assistant replies, has no effect on the journal. Send the same event ID when retrying the same operation, including across these two FastChat formats. A successful request streams a scoped reply and the format's terminal event after the core operation and projection return. `X-Yente-Replayed: true` identifies a recognized retry. The host acceptance sends the wire shapes directly.

An SMS JSON fixture uses `sender` equal to the route's configured fictional actor, `message_id` for the durable operation ID, and `text` for the same command used by CLI. The bearer token grants fixture access, and `sender` confirms the fixture mapping. The HTTPS response contains a JSON receipt. No carrier delivery occurs.

## Local fictional run

Build the original Idriç executable as documented in `yente/conversation/README.md`. For its pinned CI toolchain, `./.toolchain/Idric/idris2 --build yente-conversation.ipkg` yields `build/exec/yente-conversation`.

Initialize a *fresh* trusted, absolute journal directory using the supplied original Idriç `script` command:

```sh
repo="$PWD"
state_root="$(mktemp -d)"
"$repo/build/exec/yente-conversation" script "$state_root" \
  "$repo/yente/conversation/materials" \
  "$repo/yente/service-mock/fixtures/core-seed.tsv"
```

The seed includes only fictional Lio, Mira, Nera and Suri, separate private sessions, and two open person-model questions. A `couple-shared` session exists but has no permission and no transport entry point.

Start the mock TLS listener (certificate setup remains as in PR #12):

```sh
cd "$repo/yente/service-mock"
export YENTE_MOCK_TOKEN='some-long-random-test-token'
go run . -listen 127.0.0.1:8443 -routes routes.synthetic.tsv \
  -cert /tmp/yente-mock.crt -key /tmp/yente-mock.key \
  -core "$repo/build/exec/yente-conversation" \
  -state-root "$state_root" \
  -materials "$repo/yente/conversation/materials"
```

The provided `yente-curl.sh` still accepts the same four arguments. Set `YENTE_CA` to the certificate/CA file, then from a second shell:

```sh
./yente-curl.sh https://127.0.0.1:8443 partner-a ask-1 '/ask'
./yente-curl.sh https://127.0.0.1:8443 partner-a reply-1 '/reply lio-private-p1 wish I would like weekly visits.'
./yente-curl.sh https://127.0.0.1:8443 partner-a say-1 '/wish I prefer Sunday afternoons.'
./yente-curl.sh https://127.0.0.1:8443 partner-b context-1 '/context'
./yente-curl.sh https://127.0.0.1:8443 partner-a fix-1 '/correct lio-private-e2 wish I meant monthly afternoons.'
./yente-curl.sh https://127.0.0.1:8443 partner-a context-1 '/context'
./yente-curl.sh https://127.0.0.1:8443 partner-a consent-1 '/withdraw-consent'
./yente-curl.sh https://127.0.0.1:8443 partner-a say-2 '/wish This must be refused.'
```

The `-core` executable is real: no replacement journal interpreter is used at runtime. The expected IDs above assume a new state directory and successful seed. Responses identify themselves as **deterministic fictional mock**, not model-generated prose. Journal event retries survive gateway restarts; old generated question wording is *not* replayed by the core after withdrawal/correction.

The [conversation contract](../conversation/README.md#model-request-and-response-framing) describes admission and `recover-answer`. `TestRealCoreAdmissionRecovery` exercises a committed SMS operation, an authored plan, recovery in a fresh core process and withholding after correction or consent withdrawal. The HTTPS gateway can admit authored plans as described below. No live model runs in the gateway.

## Verification and limits

Run `go test -race ./...` and `go vet ./...` in this directory. Set `YENTE_CORE_BINARY` and `YENTE_CORE_MATERIALS` to canonical absolute paths to exercise the compiled core. `TestRealCoreE2E` covers CLI questions, replies and corrections. `TestRealCoreAcrossFixtureTransports` writes a FastChat command, corrects it through simulated SMS, checks through CLI, restarts against the same journal and tests collision and withdrawal behavior. Both tests skip if the executable or materials are missing.

This remains fictional-only. The route label and shared bearer token are not authentication. Storage is the existing single-process trusted-path journal with its documented atomic rename and lock limits; it is not encrypted or a multi-process transaction. Never use this with real relationship stories or deploy it as a participant service. Consent withdrawal withholds future gateway context and blocks new retained accounts; it does not erase the original audit journal. No compatibility predictions, LLM intelligence, live SMS or FastChat stateful UI are claimed.


## Recorded answers through the actual core (opt-in)

The additional `-recorded-plans` flag enables `/recorded ORIGINAL_EVENT_ID` over the same route and transport family as a previous typed account, reply or correction. It requires `-core` and `-fixture-tokens`. The TSV file contains one original, **assistant-authored fictional** seven-field plan per enabled private core route, prefixed by the route name. Shared and scripted handoff routes cannot have plans. `fixtures/recorded-plans.synthetic.tsv` contains examples. The file is loaded once at startup. No client-provided plan or model output is admitted.

**Copy the last line of the acknowledgement** and send it as the next command. For example, a client may choose the event ID internally. The acknowledgement then ends with a line such as `/recorded input-001`, in the visible assistant text or the JSON `reply` field. The command always refers to the submitted event, even on retry after a later account. Use opaque event IDs without personal details or secrets. The gateway only adds this line for a route with a configured plan while both discussion and retention are allowed. It checks permission again when executing the command.

For `/correct`, use the ID labeled `correction target`. A retry can show `correction target mira-private-e1; latest mira-private-e2` when another report arrived in the meantime. The gateway retrieves the original event receipt from Idriç and checks that the evidence is still current for that participant. A superseded account has no correction target. Withdrawing permission hides both IDs.

For a FastChat Chat Completions or Responses request, submit a typed input with `X-Yente-Event-ID: input-001`, then send `/recorded input-001` in the last user message on the same route. Both FastChat wire formats use the same event namespace. For simulated SMS, send an initial body such as `{"sender":"lio","message_id":"input-001","text":"/wish A fictional preference."}`, then a second body with `"text":"/recorded input-001"`. CLI behaves similarly with `X-Yente-Event-ID` on the original input. The `/recorded` operation is an admission/recovery command, not a new attributed input; it needs no new event ID header.

The Go bridge first uses the core's `show` projection to verify the configured solo session and current consent, then calls `recover-answer` for the source event. A permitted recovery returns the **exact** core-stored wording and sets `X-Yente-Replayed: true` on FastChat. With no existing answer receipt, the bridge calls `request`, writes the pinned fixture into a private temporary file, and invokes `accept-event`. The Idriç core checks and persists the plan, input association, audience, and current request. A retry after a lost network acknowledgement recovers the stored answer without a second journal append. After correction or withdrawal, the core can refuse the old answer; the gateway never replays it from Go memory.

Run from `yente/service-mock` with the actual compiled Idriç core and fictional seed. Add `-recorded-plans fixtures/recorded-plans.synthetic.tsv` to the server's arguments. `TestRealCoreRecordedGatewayAcrossTransports` reads the returned commands from Chat Completions, Responses, simulated SMS and CLI over TLS/HTTP2. It exercises same-route admission, negative controls across participants and channels, retries, restart, conflicting input, correction and withdrawal.

**Limit:** this is an explicitly requested two-step recorded-response fixture. It neither starts an independent model nor automatically answers arbitrary text. A new `/recorded` admission projects the *current* request; it does not reconstruct the request at the original source event time if other changes intervened. The core checks freshness at admission, and rejects mismatched or obsolete plans, but the system does not claim general asynchronous provider reply orchestration or protection against every possible delayed semantic mismatch. It remains unsuitable for real participants, carrier SMS, or confidential records.

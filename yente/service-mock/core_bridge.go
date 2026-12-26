package main

// This is a transport adapter for the existing Idriç executable, NOT another
// conversation engine. The journal, evidence revisions, consent, questions and
// event idempotence remain exclusively owned by yente-conversation.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const maxCoreOutput = 1 << 20

type CoreBridge struct {
	Binary, StateRoot, Materials string
	RecordedPlans map[string]string // immutable fictional plans; never a journal
	mu                           sync.Mutex // serialize script/show across this gateway instance
	run                          func(context.Context, ...string) (string, error)
}

func newCoreBridge(binary, root, materials string) (*CoreBridge, error) {
	for _, path := range []string{binary, root, materials} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return nil, errors.New("Idriç executable, journal root and materials must use canonical absolute paths")
		}
	}
	if info, err := os.Stat(binary); err != nil || info.IsDir() || info.Mode()&0111 == 0 {
		return nil, errors.New("Idriç executable is missing or is not executable")
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, errors.New("Idriç journal root must exist and be a trusted directory")
	}
	if _, err := os.Stat(filepath.Join(materials, "challenges.tsv")); err != nil {
		return nil, errors.New("Idriç challenge materials are missing")
	}
	bridge := &CoreBridge{Binary: binary, StateRoot: root, Materials: materials}
	bridge.run = func(ctx context.Context, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, binary, args...)
		// The executable reads fixture-only paths. No shell interpolation.
		out, err := cmd.CombinedOutput()
		if len(out) > maxCoreOutput {
			return "", errors.New("Idriç output exceeds size limit")
		}
		if err != nil {
			return string(out), fmt.Errorf("Idriç process failed: %w", err)
		}
		return string(out), nil
	}
	return bridge, nil
}

// write a private, ephemeral command file for the real `script` interface.
func (b *CoreBridge) script(ctx context.Context, command string) (string, error) {
	file, err := os.CreateTemp("", "yente-script-*.tsv")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	if _, err := io.WriteString(file, command+"\n"); err != nil {
		file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	return b.run(ctx, "script", b.StateRoot, b.Materials, file.Name())
}

type coreView struct {
	discussion, retention            bool
	accounts, interpretations        int
	latestID, latestKind             string
	correctionID                     string
	activeQuestionID, activeQuestion string
}

// A length-prefixed row is a sequence of Unicode scalar counts followed by
// exactly that many characters. Do NOT split on tabs or decode private text as
// commands. In this bridge the resulting account passages are never returned.
func parseFramedRow(line string) ([]string, error) {
	if line == "" {
		return nil, errors.New("empty row")
	}
	runeLine := []rune(line)
	fields := make([]string, 0, 12)
	for at := 0; at < len(runeLine); {
		start := at
		for at < len(runeLine) && runeLine[at] >= '0' && runeLine[at] <= '9' {
			at++
		}
		if at == start || at >= len(runeLine) || runeLine[at] != ':' || at-start > 7 {
			return nil, errors.New("bad length framing")
		}
		size, err := strconv.Atoi(string(runeLine[start:at]))
		if err != nil || size < 0 || size > maxCoreOutput {
			return nil, errors.New("bad field length")
		}
		at++
		if size > len(runeLine)-at {
			return nil, errors.New("truncated framed value")
		}
		fields = append(fields, string(runeLine[at:at+size]))
		at += size
		if len(fields) > 24 {
			return nil, errors.New("too many fields")
		}
	}
	return fields, nil
}

// Only the real Idriç `show` operation supplies this projection. Nothing is
// constructed from client history or from another route's journal entries.
func (b *CoreBridge) view(ctx context.Context, route Route) (coreView, error) {
	return b.viewForInput(ctx, route, "")
}

func (b *CoreBridge) viewForInput(ctx context.Context, route Route, evidenceID string) (coreView, error) {
	output, err := b.script(ctx, "show\t"+route.Session)
	if err != nil {
		return coreView{}, err
	}
	if len(output) > maxCoreOutput || !strings.HasPrefix(output, "CONTEXT\t"+route.Session+"\n") {
		return coreView{}, errors.New("Idriç context operation was not accepted")
	}
	var view coreView
	hasSession, hasMode := false, false
	for _, line := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(output, "CONTEXT\t"+route.Session+"\n"), "\n"), "\n") {
		if line == "" {
			continue
		}
		fields, err := parseFramedRow(line)
		if err != nil || len(fields) == 0 {
			return coreView{}, errors.New("malformed Idriç context row")
		}
		switch fields[0] {
		case "session":
			if hasSession || len(fields) != 6 || fields[1] != route.Session || fields[2] != route.Role ||
				!containsActor(fields[4], route.Actor) {
				return coreView{}, errors.New("route disagrees with Idriç session identity")
			}
			hasSession = true
		case "mode":
			if hasMode || len(fields) != 6 || (fields[1] != "True" && fields[1] != "False") || (fields[2] != "True" && fields[2] != "False") {
				return coreView{}, errors.New("malformed Idriç permissions")
			}
			view.discussion = fields[1] == "True"
			view.retention = fields[2] == "True"
			hasMode = true
		case "evidence":
			if len(fields) != 9 {
				return coreView{}, errors.New("malformed Idriç evidence")
			}
			if fields[7] == "current" {
				view.accounts++
				view.latestID, view.latestKind = fields[1], fields[3]
				if fields[1] == evidenceID && fields[2] == route.Actor {
					view.correctionID = evidenceID
				}
			}
		case "tentative":
			view.interpretations++
		case "previous-question":
			if len(fields) != 5 {
				return coreView{}, errors.New("malformed question")
			}
			if fields[2] == "active" {
				view.activeQuestion, view.activeQuestionID = fields[3], fields[4]
			}
		}
	}
	if !hasSession || !hasMode {
		return coreView{}, errors.New("missing Idriç session/permissions")
	}
	return view, nil
}
func containsActor(csv, actor string) bool {
	for _, value := range strings.Split(csv, ",") {
		if value == actor {
			return true
		}
	}
	return false
}

// Idriç appends -eN to a session that can already fill the 96-byte ID limit.
// Only the core's own session-scoped evidence format may exceed that limit.
func validEvidenceID(session, id string) bool {
	if validID(id) {
		return true
	}
	sequence, ok := strings.CutPrefix(id, session+"-e")
	if !ok || !validID(session) || sequence == "" || sequence[0] == '0' {
		return false
	}
	_, err := strconv.ParseUint(sequence, 10, 64)
	return err == nil
}

// Explicit verbs keep a question, wish and hypothetical distinct from a report.
// A free-form chat utterance is never silently turned into factual evidence.
func coreCommand(route Route, eventID, input string) (string, string, error) {
	if !utf8.ValidString(input) || len(input) > maxMessageBytes ||
		strings.ContainsAny(input, "\t\r\n\x00") {
		return "", "", errors.New("command must be one clean UTF-8 line")
	}
	if input == "/context" {
		return "context", "", nil
	}
	if input == "/withdraw-consent" {
		return "consent", "event\t" + eventID + "\tconsent\t" + route.Session + "\tno\tno", nil
	}
	if input == "/ask" {
		return "ask", "event\t" + eventID + "\task-next\t" + route.Session, nil
	}
	word, tail, ok := strings.Cut(input, " ")
	if !ok || tail == "" {
		return "", "", errors.New("use /report TEXT, /wish TEXT, /ask, /reply QUESTION KIND TEXT, /correct EVIDENCE KIND TEXT, /context or /withdraw-consent")
	}
	kind := ""
	switch word {
	case "/report":
		kind = "report"
	case "/wish":
		kind = "wish"
	case "/hearsay":
		kind = "hearsay"
	case "/hypothetical":
		kind = "hypothetical"
	case "/agreement-report":
		kind = "agreement-report"
	}
	if kind != "" {
		if strings.TrimSpace(tail) == "" {
			return "", "", errors.New("account text cannot be empty")
		}
		return "account", "event\t" + eventID + "\tsay\t" + route.Session + "\t" + route.Actor + "\t" + kind + "\t\tfictional-time\t" + tail, nil
	}
	if word == "/correct" || word == "/reply" {
		target, rest, ok := strings.Cut(tail, " ")
		validTarget := validID(target)
		if word == "/correct" {
			validTarget = validEvidenceID(route.Session, target)
		}
		if !ok || !validTarget || strings.TrimSpace(rest) == "" {
			return "", "", errors.New("correction/reply requires an identifier, kind, and wording")
		}
		sourceKind, wording, ok := strings.Cut(rest, " ")
		if !ok || strings.TrimSpace(wording) == "" {
			return "", "", errors.New("correction/reply requires explicit kind and wording")
		}
		switch sourceKind {
		case "report", "hearsay", "wish", "hypothetical", "agreement-report":
		default:
			return "", "", errors.New("invalid account kind")
		}
		operation := "correct"
		if word == "/reply" {
			operation = "reply"
		}
		return operation, "event\t" + eventID + "\t" + operation + "\t" + route.Session + "\t" + route.Actor + "\t" + target + "\t" + sourceKind + "\t\tfictional-time\t" + wording, nil
	}
	return "", "", errors.New("unrecognized explicit fictional command")
}

func coreEventID(route Route, channel, userID string) string {
	sum := sha256.Sum256([]byte(route.Name + "\x00" + channel + "\x00" + userID))
	return "transport-" + hex.EncodeToString(sum[:16])
}

func coreStatus(output string) int {
	switch {
	case strings.Contains(output, "\tstale:"):
		return http.StatusConflict
	case strings.Contains(output, "\tforbidden:"):
		return http.StatusForbidden
	case strings.Contains(output, "\tunknown:"), strings.Contains(output, "\tinvalid:"):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusBadGateway
	}
}

type coreFailure struct {
	status  int
	message string
}

func (g *Gateway) respondCoreJSON(w http.ResponseWriter, r *http.Request, route Route, channel, id, input string) {
	reply, failure := g.executeCore(r.Context(), route, channel, id, input)
	if failure != nil {
		http.Error(w, failure.message, failure.status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(reply)
}

func (g *Gateway) executeCore(ctx context.Context, route Route, channel, id, input string) (transportReply, *coreFailure) {
	if !validMessage(input) {
		return transportReply{}, &coreFailure{http.StatusUnprocessableEntity, "invalid fictional command"}
	}
	if strings.HasPrefix(input, "/recorded ") {
		return g.executeRecorded(ctx, route, channel, input)
	}
	if id != "" && !validID(id) {
		return transportReply{}, &coreFailure{http.StatusUnprocessableEntity, "invalid event identity"}
	}
	if input != "/context" && id == "" {
		return transportReply{}, &coreFailure{http.StatusUnprocessableEntity, "state-changing commands require an event identity"}
	}
	eventID := coreEventID(route, channel, id)
	operation, command, err := coreCommand(route, eventID, input)
	if err != nil {
		return transportReply{}, &coreFailure{http.StatusUnprocessableEntity, err.Error()}
	}

	// A single local prototype process owns its trusted journal root.
	g.Core.mu.Lock()
	defer g.Core.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// Resolve local route identity before committing a command. The projection
	// after the command is a fresh read so retries respect current consent.
	view, err := g.Core.view(ctx, route)
	if err != nil {
		return transportReply{}, &coreFailure{http.StatusBadGateway, "Idriç scoped context unavailable"}
	}
	var emitted string
	if operation != "context" {
		eventCommand := command
		if g.statefulFixtures() {
			command = "transport-" + command
		}
		emitted, err = g.Core.script(ctx, command)
		if err != nil {
			return transportReply{}, &coreFailure{http.StatusBadGateway, "Idriç core unavailable"}
		}
		if !strings.HasPrefix(emitted, "OK\t") && !strings.HasPrefix(emitted, "YENTA\t") {
			return transportReply{}, &coreFailure{coreStatus(emitted), "Idriç rejected fictional command"}
		}
		if strings.Count(strings.TrimSuffix(emitted, "\n"), "\n") != 0 {
			return transportReply{}, &coreFailure{http.StatusBadGateway, "unexpected Idriç output"}
		}
		var evidenceID string
		if view.discussion && view.retention && (operation == "account" || operation == "reply" || operation == "correct") {
			receipt := emitted
			// An opaque transport retry confirms the exact input already exists.
			// The identical event returns its receipt without a second append.
			if g.statefulFixtures() && emitted == "OK\treplayed\t"+eventID+"\n" {
				receipt, err = g.Core.script(ctx, eventCommand)
				if err != nil {
					return transportReply{}, &coreFailure{http.StatusBadGateway, "Idriç input receipt unavailable"}
				}
			}
			verb := operation
			if verb == "account" {
				verb = "say"
			}
			target, ok := strings.CutPrefix(strings.TrimSuffix(receipt, "\n"), "OK\t"+verb+"\t")
			if !ok || !validEvidenceID(route.Session, target) {
				return transportReply{}, &coreFailure{http.StatusBadGateway, "unexpected Idriç input receipt"}
			}
			evidenceID = target
		}
		view, err = g.Core.viewForInput(ctx, route, evidenceID)
		if err != nil {
			return transportReply{}, &coreFailure{http.StatusBadGateway, "Idriç scoped context unavailable"}
		}
	}
	reply := "Yente deterministic fictional mock (" + route.Name + "): "
	if !view.discussion || !view.retention {
		reply += "discussion or retention permission withdrawn; no account history or question is disclosed. The audit journal is not erased."
	} else {
		switch operation {
		case "ask":
			if strings.HasPrefix(emitted, "YENTA\t"+route.Session+"\t") && view.activeQuestionID != "" {
				reply += "question " + view.activeQuestionID + ": " + view.activeQuestion
			} else {
				reply += "a prior question was not replayed; use /context for the current session."
			}
		case "account", "reply", "correct":
			reply += fmt.Sprintf("%s recorded by Idriç; %d current attributed account(s)", operation, view.accounts)
			if view.correctionID != "" {
				reply += "; correction target " + view.correctionID
			} else {
				reply += "; original account superseded or unavailable for correction"
			}
			if view.latestID != "" {
				reply += "; latest " + view.latestID + " (" + view.latestKind + ")"
			}
			reply += ". No conversational inference."
			// Some clients generate the event header internally. Give them a
			// copyable command for this input, even on a retry after a newer
			// account. The current projection's latest evidence ID may differ.
			if g.statefulFixtures() && g.Core.RecordedPlans[route.Name] != "" {
				reply += "\n/recorded " + id
			}
		case "context":
			reply += fmt.Sprintf("%d current attributed account(s), %d active interpretation(s)", view.accounts, view.interpretations)
			if view.latestID != "" {
				reply += "; latest " + view.latestID + " (" + view.latestKind + ")"
			}
			if view.activeQuestionID != "" {
				reply += "; latest question " + view.activeQuestionID + ": " + view.activeQuestion
			}
			reply += ". No cross-recipient data."
		default:
			reply += "Idriç accepted the fictional command."
		}
	}
	return transportReply{Route: route.Name, Channel: channel, Session: route.Session, Reply: reply, Replayed: strings.HasPrefix(emitted, "OK\treplayed\t")}, nil
}

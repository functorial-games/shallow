package main

// Recorded, fictional responses only. The Go gateway neither interprets the
// conversation nor owns a journal: request, admission, and recovery are all
// performed by the original Idriç core against its durable state.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Each row is ROUTE followed by one complete seven-field Idriç plan.
// Pin the response before running the server; there is no client-supplied plan.
func loadRecordedPlans(reader io.Reader, routes map[string]Route) (map[string]string, error) {
	data, err := io.ReadAll(io.LimitReader(reader, 32769))
	if err != nil || len(data) > 32768 || !utf8.Valid(data) {
		return nil, errors.New("invalid or oversized fictional plan file")
	}
	plans := make(map[string]string)
	for number, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 8 || fields[1] != "plan" || !validID(fields[0]) {
			return nil, fmt.Errorf("fictional plan line %d: expected ROUTE and seven plan fields", number+1)
		}
		route, exists := routes[fields[0]]
		if !exists || (route.Role != "partner" && route.Role != "parent" && route.Role != "friend") {
			return nil, fmt.Errorf("fictional plan line %d: expected a private core route", number+1)
		}
		if _, exists := plans[route.Name]; exists {
			return nil, fmt.Errorf("fictional plan line %d: duplicate route", number+1)
		}
		for _, field := range fields[2:] {
			if strings.ContainsAny(field, "\r\n\x00") {
				return nil, fmt.Errorf("fictional plan line %d: unframed text", number+1)
			}
		}
		if fields[2] == "" || fields[3] == "" || fields[7] == "" || len(line) > maxMessageBytes {
			return nil, fmt.Errorf("fictional plan line %d: invalid plan", number+1)
		}
		plans[route.Name] = strings.Join(fields[1:], "\t") + "\n"
	}
	if len(plans) == 0 {
		return nil, errors.New("no fictional recorded plans")
	}
	return plans, nil
}

func parseCoreAnswer(output, session, event string) (string, error) {
	if !strings.HasSuffix(output, "\n") || strings.Count(output, "\n") != 1 {
		return "", errors.New("Idriç answer is not a single record")
	}
	fields := strings.Split(strings.TrimSuffix(output, "\n"), "\t")
	if len(fields) != 6 || fields[0] != "ANSWER" || fields[1] != session || fields[2] != event ||
		!validID(fields[3]) || fields[4] == "" || !validMessage(fields[5]) ||
		strings.ContainsAny(fields[5], "\r\n\t") {
		return "", errors.New("Idriç answer violates scope or framing")
	}
	return fields[5], nil
}

func failureFromCore(output string, runErr error) *coreFailure {
	if strings.HasPrefix(output, "ERR\t") {
		return &coreFailure{coreStatus(output), "Idriç refused the fictional operation"}
	}
	if runErr != nil {
		return &coreFailure{http.StatusBadGateway, "Idriç process unavailable"}
	}
	return &coreFailure{http.StatusBadGateway, "unexpected Idriç output"}
}

// /recorded ORIGINAL_EVENT_ID uses the *same channel's* previously submitted
// /report, /wish, /reply, or /correct event. It never creates a second input.
// Core recover-answer is consulted first: a correction, consent withdrawal,
// or changed session refuses recovery rather than disclosing old wording.
// When no answer has been admitted, the core's current request is captured and
// the recorded plan is presented to its strict accept-event entrypoint.
func (g *Gateway) executeRecorded(ctx context.Context, route Route, channel, input string) (transportReply, *coreFailure) {
	if !g.statefulFixtures() || g.Core.RecordedPlans == nil {
		return transportReply{}, &coreFailure{http.StatusForbidden, "recorded fictional replies are not configured"}
	}
	clientEvent, ok := strings.CutPrefix(input, "/recorded ")
	if !ok || !validID(clientEvent) {
		return transportReply{}, &coreFailure{http.StatusUnprocessableEntity, "provide one original fictional event ID"}
	}
	plan, exists := g.Core.RecordedPlans[route.Name]
	if !exists {
		return transportReply{}, &coreFailure{http.StatusForbidden, "no recorded plan for this fictional route"}
	}
	event := coreEventID(route, channel, clientEvent)
	g.Core.mu.Lock()
	defer g.Core.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	view, err := g.Core.view(ctx, route)
	if err != nil {
		return transportReply{}, &coreFailure{http.StatusBadGateway, "Idriç scoped context unavailable"}
	}
	if !view.discussion || !view.retention {
		return transportReply{}, &coreFailure{http.StatusForbidden, "current core consent does not permit a recorded answer"}
	}

	recovered, recoveryErr := g.Core.run(ctx, "recover-answer", g.Core.StateRoot, g.Core.Materials, route.Session, event)
	if recoveryErr == nil {
		wording, err := parseCoreAnswer(recovered, route.Session, event)
		if err != nil {
			return transportReply{}, &coreFailure{http.StatusBadGateway, "unframed Idriç recovery"}
		}
		return transportReply{Route: route.Name, Channel: channel, Session: route.Session, Reply: wording, Replayed: true}, nil
	}
	// The only reason to start a fresh admission is the core's explicit
	// 'no receipt' refusal. All other failures, including revocation, are final.
	if !strings.HasPrefix(recovered, "ERR\tadmission\tunknown: answer receipt\n") {
		return transportReply{}, failureFromCore(recovered, recoveryErr)
	}

	scratch, err := os.MkdirTemp("", "yente-recorded-*")
	if err != nil {
		return transportReply{}, &coreFailure{http.StatusBadGateway, "cannot create ephemeral request directory"}
	}
	defer os.RemoveAll(scratch)
	requestPath := filepath.Join(scratch, "request.txt")
	planPath := filepath.Join(scratch, "plan.tsv")
	if err := os.WriteFile(planPath, []byte(plan), 0600); err != nil {
		return transportReply{}, &coreFailure{http.StatusBadGateway, "cannot prepare recorded plan"}
	}
	output, err := g.Core.run(ctx, "request", g.Core.StateRoot, g.Core.Materials, route.Session, requestPath)
	if err != nil || output != "OK\trequest\t"+route.Session+"\n" {
		return transportReply{}, failureFromCore(output, err)
	}
	admitted, err := g.Core.run(ctx, "accept-event", g.Core.StateRoot, g.Core.Materials,
		route.Session, event, requestPath, planPath)
	if err != nil {
		return transportReply{}, failureFromCore(admitted, err)
	}
	wording, err := parseCoreAnswer(admitted, route.Session, event)
	if err != nil {
		return transportReply{}, &coreFailure{http.StatusBadGateway, "unframed Idriç admission"}
	}
	return transportReply{Route: route.Name, Channel: channel, Session: route.Session, Reply: wording}, nil
}

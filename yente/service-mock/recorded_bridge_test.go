package main

import (
	"strings"
	"testing"
)

func TestRecordedPlansRejectCrossScopeAndUnframedPlans(t *testing.T) {
	routes, err := loadRoutes(strings.NewReader(sampleRoutes))
	if err != nil { t.Fatal(err) }
	routes["handoff"] = Route{Name: "handoff", Role: "demo"}
	for _, candidate := range []string{
		"shared\tplan\tpause\ttarget\t-\t-\t-\twording\n",
		"handoff\tplan\tpause\ttarget\t-\t-\t-\twording\n",
		"partner-a\tplan\tpause\ttarget\t-\t-\t-\twording\npartner-a\tplan\tpause\ttarget\t-\t-\t-\twording\n",
		"partner-c\tplan\tpause\ttarget\t-\t-\t-\twording\n",
		"partner-a\tplan\tpause\ttarget\t-\t-\t-\n",
		"partner-a\tplan\tpause\ttarget\t-\t-\t-\twording\tmore\n",
	} {
		if _, err := loadRecordedPlans(strings.NewReader(candidate), routes); err == nil {
			t.Fatalf("accepted %q", candidate)
		}
	}
	valid := "partner-a\tplan\tpause\tbounded\t-\t-\t-\tI will not infer anything else.\n"
	plans, err := loadRecordedPlans(strings.NewReader(valid), routes)
	if err != nil || plans["partner-a"] != strings.TrimPrefix(valid, "partner-a\t") {
		t.Fatalf("plan fixture: %#v %v", plans, err)
	}
}

func TestCoreAnswerDoesNotTrustCrossSessionOrExtraRecords(t *testing.T) {
	source := "ANSWER\tlio-private\ttransport-abc\tlio-private-p1\tpause\tRecorded fictional answer\n"
	if text, err := parseCoreAnswer(source, "lio-private", "transport-abc"); err != nil || text != "Recorded fictional answer" {
		t.Fatal(text, err)
	}
	for _, bad := range []string{
		strings.Replace(source, "lio-private\ttransport-abc", "mira-private\ttransport-abc", 1),
		strings.Replace(source, "transport-abc", "transport-other", 1),
		source + "ANSWER\tanything\n",
		"ERR\tadmission\tforbidden: withdrawn\n",
		strings.Replace(source, "pause", "pause\tinjected", 1),
	} {
		if _, err := parseCoreAnswer(bad, "lio-private", "transport-abc"); err == nil {
			t.Fatal("accepted:", bad)
		}
	}
}

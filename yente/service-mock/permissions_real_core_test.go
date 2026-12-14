package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Every operation loads the same journal in a new process. Script failures
// are individual ERR rows, even when the process itself succeeds.
func TestRealCoreConsentAndCorrection(t *testing.T) {
	binary, materials := os.Getenv("YENTE_CORE_BINARY"), os.Getenv("YENTE_CORE_MATERIALS")
	if binary == "" || materials == "" {
		t.Skip("requires compiled Idriç core")
	}
	root := t.TempDir()
	run := func(success bool, args ...string) string {
		t.Helper()
		data, err := exec.Command(binary, args...).CombinedOutput()
		if (err == nil) != success {
			t.Fatalf("%s: %v, %s", args[0], err, data)
		}
		return string(data)
	}
	script := func(want string, lines ...string) string {
		t.Helper()
		path := filepath.Join(root, "operation.tsv")
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		out := run(true, "script", root, materials, path)
		if !strings.Contains(out, want) || strings.Count(out, "ERR\t") != strings.Count(want, "ERR\t") {
			t.Fatalf("expected %q in %q", want, out)
		}
		return out
	}
	const draft = "proposal\ta\tsol\tintro\tuma\tb\tOne visit."
	const approve = "approve\tsol\tintro\t1\tOne visit."
	const deliver = "deliver\tsol\tintro\t1\td2"
	script("OK\tapprove", "person\tsol", "person\tuma",
		"session\ta\tpartner\tsol\tsol\tPRIVATE-PURPOSE",
		"session\tb\tpartner\tuma\tuma\tOther session",
		"consent\ta\tyes\tyes", "consent\tb\tyes\tyes",
		"dimension\ta\treading\tReading\tstory\tWhat happened?",
		"say\ta\tsol\thypothetical\t-\td1\tPRIVATE-STORY",
		"answer\ta\thypothetical\tmeaning\ta-e1\t-\t-\tWhat should you do?",
		"reply\ta\tsol\ta-p1\thypothetical\t-\td1\tKeep reading.",
		"event\ttrain\tsay\ta\tsol\treport\t-\td1\tTrain at seven.", draft, approve)
	script("OK\tcorrect", "correct\ta\tsol\ta-e3\treport\t-\td2\tTrain at eight.")
	view := script("What should you do?", "show\ta")
	if !strings.Contains(view, "8:reply-to4:a-e24:a-p1") || strings.Contains(view, "Train at seven.") {
		t.Fatalf("unrelated question lost its answer or stale evidence survived: %s", view)
	}
	script("ERR\tdeliver\tforbidden", deliver)
	script("ERR\tapprove\tforbidden", approve)
	script("ERR\tadmit-answer\tforbidden", "admit-answer\ta\ttrain\tpause\tunknown\t-\t-\t-\tToo late.")
	view = script("OK\tcorrect", "correct\ta\tsol\ta-e1\treport\t-\td2\tDifferent story.", "show\ta")
	if strings.Contains(view, "What should you do?") || strings.Contains(view, "reply-to") {
		t.Fatal("question about corrected premise still available")
	}
	script("OK\tapprove", strings.Replace(draft, "intro", "hold", 1), "approve\tsol\thold\t1\tOne visit.")
	script("OK\tsay", "event\tchange\tsay\ta\tsol\twish\t-\td2\tPlease wait.")
	script("OK\tsay", "event\tchange\tsay\ta\tsol\twish\t-\td2\tPlease wait.")
	script("ERR\tdeliver\tstale", "deliver\tsol\thold\t1\td2")
	script("ERR\tapprove\tstale", "approve\tsol\thold\t1\tOne visit.")
	script("OK\tapprove", "approve\tsol\thold\t2\tOne visit.")
	script("OK\tconsent", "consent\tb\tno\tyes")
	script("ERR\tdeliver\tforbidden", "deliver\tsol\thold\t2\td2")
	script("ERR\tproposal\tforbidden", strings.Replace(draft, "intro", "denied", 1))
	script("OK\tconsent", "consent\tb\tyes\tyes")
	script("ERR\tdeliver\tforbidden", "deliver\tsol\thold\t2\td2")
	script("OK\tdeliver", strings.Replace(draft, "intro", "fresh", 1),
		"approve\tsol\tfresh\t1\tOne visit.", "deliver\tsol\tfresh\t1\td3")
	script("OK\tapprove", strings.Replace(draft, "intro", "later", 1), "approve\tsol\tlater\t1\tOne visit.")
	for _, mode := range []string{"no\tyes", "yes\tno", "no\tno"} {
		view = script("OK\tconsent", "consent\ta\t"+mode, "show\ta")
		if strings.Contains(view, "PRIVATE-") || strings.Contains(view, "evidence") || strings.Contains(view, "dimension") {
			t.Fatalf("account data still available after %s: %s", mode, view)
		}
		path := filepath.Join(root, "forbidden-request")
		out := run(false, "request", root, materials, "a", path)
		if _, err := os.Stat(path); !os.IsNotExist(err) || !strings.Contains(out, "forbidden") {
			t.Fatalf("request was not refused cleanly: %s", out)
		}
		script("ERR\tdeliver\tforbidden", "deliver\tsol\tlater\t1\td4")
	}
	script("OK\trevoke", "revoke\tsol\tfresh")
	if strings.Contains(script("CONTEXT\tb", "show\tb"), "One visit.") {
		t.Fatal("revoked delivery remains visible")
	}
	script("OK\tconsent", "consent\ta\tyes\tyes")
	script("ERR\tdeliver\tforbidden", "deliver\tsol\tlater\t1\td4")
	// A repeated revocation cannot invalidate a new, independent draft
	// created by the former recipient after the first revocation.
	script("OK\tapprove", "proposal\tb\tuma\treturning\tsol\ta\tIndependent.",
		"approve\tuma\treturning\t1\tIndependent.")
	script("OK\trevoke", "revoke\tsol\tfresh")
	script("OK\tdeliver", "deliver\tuma\treturning\t1\td5")
}

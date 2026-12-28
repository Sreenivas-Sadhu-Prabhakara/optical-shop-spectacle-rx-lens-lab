package optical

import (
	"math/rand"
	"strings"
	"testing"
)

func newJob() Job {
	return Job{ID: "J-0001", OrderedOn: "2026-12-01", Events: []Event{{Seq: 1, Kind: KindStatus, Status: Ordered, On: "2026-12-01"}}}
}

func must(t *testing.T, j *Job, in EventInput, today string) Event {
	t.Helper()
	e, err := Append(j, in, today, today+"T10:00:00Z")
	if err != nil {
		t.Fatalf("Append(%+v): %v", in, err)
	}
	return e
}

func TestForwardOnly(t *testing.T) {
	j := newJob()
	must(t, &j, EventInput{Kind: KindStatus, Status: AtLab}, "2026-12-02")
	if _, err := Append(&j, EventInput{Kind: KindStatus, Status: Ordered}, "2026-12-02", ""); err == nil {
		t.Fatal("moved back to ordered")
	}
	if _, err := Append(&j, EventInput{Kind: KindStatus, Status: AtLab}, "2026-12-02", ""); err == nil {
		t.Fatal("repeated at-lab")
	}
	// Risk 4: ready needs the lenses checked; collected needs ready.
	if _, err := Append(&j, EventInput{Kind: KindStatus, Status: Ready}, "2026-12-03", ""); err == nil || !strings.Contains(err.Error(), "check the finished lenses") {
		t.Fatalf("ready without check: %v", err)
	}
	if _, err := Append(&j, EventInput{Kind: KindStatus, Status: Collected}, "2026-12-03", ""); err == nil {
		t.Fatal("collected before ready")
	}
	must(t, &j, EventInput{Kind: KindStatus, Status: Ready, Checked: true}, "2026-12-04")
	must(t, &j, EventInput{Kind: KindStatus, Status: Collected, On: "2026-12-05"}, "2026-12-06")
	s := Replay(j)
	if s.Status != Collected || s.CollectedOn != "2026-12-05" {
		t.Fatalf("%+v", s)
	}
	if _, err := Append(&j, EventInput{Kind: KindStatus, Status: Cancelled, Note: "x"}, "2026-12-06", ""); err == nil {
		t.Fatal("changed a closed job")
	}
}

func TestDatesOnEvents(t *testing.T) {
	j := newJob()
	if _, err := Append(&j, EventInput{Kind: KindStatus, Status: AtLab, On: "2026-12-09"}, "2026-12-08", ""); err == nil {
		t.Fatal("future date accepted")
	}
	if _, err := Append(&j, EventInput{Kind: KindStatus, Status: AtLab, On: "2026-11-30"}, "2026-12-08", ""); err == nil {
		t.Fatal("date before the order accepted")
	}
	e := must(t, &j, EventInput{Kind: KindStatus, Status: AtLab}, "2026-12-08")
	if e.On != "2026-12-08" {
		t.Fatalf("default date %s", e.On)
	}
}

func TestMessageOnlyWhenReady(t *testing.T) {
	j := newJob()
	if _, err := Append(&j, EventInput{Kind: KindMessage, Channel: "sms"}, "2026-12-02", ""); err == nil {
		t.Fatal("message marked sent before ready")
	}
	must(t, &j, EventInput{Kind: KindStatus, Status: Ready, Checked: true}, "2026-12-02")
	if _, err := Append(&j, EventInput{Kind: KindMessage, Channel: "pigeon"}, "2026-12-02", ""); err == nil {
		t.Fatal("unknown channel accepted")
	}
	must(t, &j, EventInput{Kind: KindMessage, Channel: "whatsapp"}, "2026-12-02")
	if s := Replay(j); s.MessageSent == nil || len(s.Warnings) != 0 {
		t.Fatalf("%+v", s)
	}
}

// Risk 4: a "ready" taken back after the customer was told must not leave a
// clean-looking job.
func TestVoidReadyAfterMessageWarns(t *testing.T) {
	j := newJob()
	must(t, &j, EventInput{Kind: KindStatus, Status: Fitted}, "2026-12-02")
	ready := must(t, &j, EventInput{Kind: KindStatus, Status: Ready, Checked: true}, "2026-12-02")
	must(t, &j, EventInput{Kind: KindMessage, Channel: "sms"}, "2026-12-02")
	if _, err := Append(&j, EventInput{Kind: KindVoid, Voids: ready.Seq}, "2026-12-03", ""); err == nil {
		t.Fatal("void without a reason accepted")
	}
	must(t, &j, EventInput{Kind: KindVoid, Voids: ready.Seq, Note: "left lens scratched on inspection"}, "2026-12-03")
	s := Replay(j)
	if s.Status != Fitted || len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0], "was told") {
		t.Fatalf("%+v", s)
	}
	if len(j.Events) != 5 {
		t.Fatalf("log should keep every entry, has %d", len(j.Events))
	}
}

func TestVoidRules(t *testing.T) {
	j := newJob()
	lab := must(t, &j, EventInput{Kind: KindStatus, Status: AtLab}, "2026-12-02")
	must(t, &j, EventInput{Kind: KindStatus, Status: Fitted}, "2026-12-02")
	for name, in := range map[string]EventInput{
		"order itself": {Kind: KindVoid, Voids: 1, Note: "x"},
		"not latest":   {Kind: KindVoid, Voids: lab.Seq, Note: "x"},
		"missing":      {Kind: KindVoid, Voids: 99, Note: "x"},
	} {
		if _, err := Append(&j, in, "2026-12-02", ""); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	v := must(t, &j, EventInput{Kind: KindVoid, Voids: 3, Note: "not fitted yet"}, "2026-12-02")
	if _, err := Append(&j, EventInput{Kind: KindVoid, Voids: 3, Note: "again"}, "2026-12-02", ""); err == nil {
		t.Fatal("voided twice")
	}
	if _, err := Append(&j, EventInput{Kind: KindVoid, Voids: v.Seq, Note: "undo"}, "2026-12-02", ""); err == nil {
		t.Fatal("voided a void")
	}
	if s := Replay(j); s.Status != AtLab {
		t.Fatalf("after void status %s", s.Status)
	}
	// once at-lab is the latest again, it can be taken back
	must(t, &j, EventInput{Kind: KindVoid, Voids: lab.Seq, Note: "never sent"}, "2026-12-02")
	if s := Replay(j); s.Status != Ordered {
		t.Fatalf("status %s", s.Status)
	}
}

func TestVoidCollectedClearsWarrantyStart(t *testing.T) {
	j := newJob()
	must(t, &j, EventInput{Kind: KindStatus, Status: Ready, Checked: true}, "2026-12-02")
	c := must(t, &j, EventInput{Kind: KindStatus, Status: Collected}, "2026-12-03")
	must(t, &j, EventInput{Kind: KindVoid, Voids: c.Seq, Note: "wrong job"}, "2026-12-03")
	if s := Replay(j); s.CollectedOn != "" || s.Status != Ready {
		t.Fatalf("%+v", s)
	}
}

// Trap 16: the order entries are stored in must not change the answer.
func TestReplayIgnoresStorageOrder(t *testing.T) {
	j := newJob()
	must(t, &j, EventInput{Kind: KindStatus, Status: AtLab}, "2026-12-02")
	f := must(t, &j, EventInput{Kind: KindStatus, Status: Fitted}, "2026-12-03")
	must(t, &j, EventInput{Kind: KindVoid, Voids: f.Seq, Note: "lab sent it back"}, "2026-12-04")
	must(t, &j, EventInput{Kind: KindStatus, Status: Fitted}, "2026-12-05")
	must(t, &j, EventInput{Kind: KindStatus, Status: Ready, Checked: true}, "2026-12-06")
	want := Replay(j)
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 50; i++ {
		k := j
		k.Events = append([]Event(nil), j.Events...)
		r.Shuffle(len(k.Events), func(a, b int) { k.Events[a], k.Events[b] = k.Events[b], k.Events[a] })
		got := Replay(k)
		if got.Status != want.Status || got.StatusOn != want.StatusOn || len(got.Voided) != len(want.Voided) {
			t.Fatalf("shuffled replay %+v, want %+v", got, want)
		}
	}
	if want.Status != Ready || want.StatusOn != "2026-12-06" {
		t.Fatalf("%+v", want)
	}
}

func TestCancelNeedsReason(t *testing.T) {
	j := newJob()
	if _, err := Append(&j, EventInput{Kind: KindStatus, Status: Cancelled}, "2026-12-02", ""); err == nil {
		t.Fatal("cancel without reason")
	}
	must(t, &j, EventInput{Kind: KindStatus, Status: Cancelled, Note: "customer changed mind"}, "2026-12-02")
	if Replay(j).Status != Cancelled {
		t.Fatal("not cancelled")
	}
}

func TestUnknownKindAndStatus(t *testing.T) {
	j := newJob()
	for _, in := range []EventInput{{Kind: "edit"}, {Kind: KindStatus, Status: "— choose —"}, {Kind: KindStatus, Status: ""}} {
		if _, err := Append(&j, in, "2026-12-02", ""); err == nil {
			t.Errorf("%+v accepted", in)
		}
	}
}

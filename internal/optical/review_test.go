package optical

import "testing"

// Review bug: after "ready" was taken back (the customer told, then the lens
// chipped) and the job became ready again, the old message still counted, so
// the page said the customer was told and would not let the shop mark the new
// message. The customer was never told the glasses were ready again.
func TestMessageForATakenBackReadyDoesNotCountForTheNextOne(t *testing.T) {
	j := newJob()
	ready := must(t, &j, EventInput{Kind: KindStatus, Status: Ready, Checked: true}, "2026-12-02")
	must(t, &j, EventInput{Kind: KindMessage, Channel: "sms"}, "2026-12-02")
	must(t, &j, EventInput{Kind: KindVoid, Voids: ready.Seq, Note: "chipped edge, back to the lab"}, "2026-12-03")
	if s := Replay(j); s.MessageSent == nil || len(s.Warnings) != 1 {
		t.Fatalf("while not ready the shop must still be warned the customer was told: %+v", s)
	}
	must(t, &j, EventInput{Kind: KindStatus, Status: AtLab}, "2026-12-03")
	must(t, &j, EventInput{Kind: KindStatus, Status: Ready, Checked: true}, "2026-12-05")
	if s := Replay(j); s.MessageSent != nil {
		t.Fatalf("ready again, but shown as already told by entry %d", s.MessageSent.Seq)
	}
	told := must(t, &j, EventInput{Kind: KindMessage, Channel: "whatsapp"}, "2026-12-05")
	must(t, &j, EventInput{Kind: KindStatus, Status: Collected}, "2026-12-06")
	if s := Replay(j); s.MessageSent == nil || s.MessageSent.Seq != told.Seq {
		t.Fatalf("the message for this readiness should still count after collection: %+v", s.MessageSent)
	}
}

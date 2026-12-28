package optical

import (
	"errors"
	"strings"
	"testing"
)

const now = "2026-12-28T09:00:00Z"
const today = "2026-12-28"

func bookWithCustomer(t *testing.T) (*Book, Customer) {
	b := New()
	b.Settings = Settings{ShopName: "Clear View Optics", Country: India}
	c, err := b.AddCustomer("Asha Rao", "98765 43210", false, now)
	if err != nil {
		t.Fatal(err)
	}
	return b, c
}

// Risk 6: one person typed two ways is caught before a second record splits
// their prescriptions.
func TestLookAlikeCustomers(t *testing.T) {
	b, c := bookWithCustomer(t)
	for _, attempt := range []struct{ name, phone string }{
		{"A. Rao", "90000 00001"},
		{"asha  rao.", "90000 00002"},
		{"Ravi Rao", "+91 98765 43210"},
	} {
		_, err := b.AddCustomer(attempt.name, attempt.phone, false, now)
		var la *ErrLookAlike
		if !errors.As(err, &la) || la.Matches[0].Customer.ID != c.ID {
			t.Fatalf("%s: err %v, want look-alike of %s", attempt.name, err, c.ID)
		}
	}
	d, err := b.AddCustomer("Ravi Rao", "98765 43210", true, now)
	if err != nil || d.ID != "C-0002" {
		t.Fatalf("confirmed different person refused: %v", err)
	}
	if m := b.LookAlikes(c.ID, c.Name, c.Phone); len(m) != 1 || m[0].Why != "same mobile number" {
		t.Fatalf("%+v", m)
	}
	if got := b.Search("asha"); len(got) != 1 {
		t.Fatalf("search by name %v", got)
	}
	if got := b.Search("43210"); len(got) != 2 {
		t.Fatalf("search by number %v", got)
	}
	if _, err := b.AddCustomer("No Phone", "", true, now); err == nil {
		t.Fatal("customer without a number")
	}
	if _, err := b.UpdateCustomer(c.ID, "Asha R. Rao", "98765 43299", false, now); err != nil {
		t.Fatal(err)
	}
}

func addRx(t *testing.T, b *Book, c Customer, in RxInput, supersedes, reason string) Rx {
	t.Helper()
	plan, err := b.AddRx(c.ID, supersedes, reason, in, today, now)
	if err != nil {
		t.Fatal(err)
	}
	return plan.Rx
}

// Risk 3: a corrected Rx names the jobs still on the old figures, keeps the
// old record, and stops new orders on it.
func TestRxCorrection(t *testing.T) {
	b, c := bookWithCustomer(t)
	rx1 := addRx(t, b, c, baseRx(), "", "")
	j, err := b.AddJob(withIDs(goodOrder(), c.ID, rx1.ID), today, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Flags(j)) != 0 {
		t.Fatal("flag before correction")
	}
	fixed := baseRx()
	fixed.Right.Axis = "80"
	if plan := b.PlanRx(c.ID, rx1.ID, "", fixed, today); !strings.Contains(fields(plan.Problems), "reason") {
		t.Fatalf("correction without reason: %v", plan.Problems)
	}
	plan := b.PlanRx(c.ID, rx1.ID, "axis misread", fixed, today)
	if len(plan.Problems) > 0 || len(plan.AffectedJobs) != 1 || plan.AffectedJobs[0] != j.ID {
		t.Fatalf("plan %+v", plan)
	}
	rx2 := addRx(t, b, c, fixed, rx1.ID, "axis misread")
	if old, _ := b.Rx(rx1.ID); old.Right.Axis != 90 {
		t.Fatal("old Rx was changed")
	}
	if j2 := b.Jobs[0]; j2.Rx.Right.Axis != 90 || len(b.Flags(j2)) != 1 || !strings.Contains(b.Flags(j2)[0], rx2.ID) {
		t.Fatalf("job %+v flags %v", j2.Rx.Right, b.Flags(j2))
	}
	if _, err := b.AddJob(withIDs(goodOrder(), c.ID, rx1.ID), today, now); err == nil || !strings.Contains(err.Error(), "corrected by "+rx2.ID) {
		t.Fatalf("order on a superseded Rx: %v", err)
	}
	if plan := b.PlanRx(c.ID, rx1.ID, "again", fixed, today); len(plan.Problems) == 0 {
		t.Fatal("corrected the same Rx twice")
	}
	if rxs := b.CustomerRxs(c.ID); len(rxs) != 2 {
		t.Fatalf("%d prescriptions", len(rxs))
	}
}

func withIDs(o OrderInput, customer, rx string) OrderInput {
	o.CustomerID, o.RxID = customer, rx
	return o
}

func TestJobsBelongToTheirCustomer(t *testing.T) {
	b, c := bookWithCustomer(t)
	d, _ := b.AddCustomer("Ben Cruz", "91234 56789", false, now)
	rx := addRx(t, b, c, baseRx(), "", "")
	if _, err := b.AddJob(withIDs(goodOrder(), d.ID, rx.ID), today, now); err == nil {
		t.Fatal("ordered on another customer's Rx")
	}
	j, err := b.AddJob(withIDs(goodOrder(), c.ID, rx.ID), today, now)
	if err != nil {
		t.Fatal(err)
	}
	if j.ID != "J-0001" || len(j.Events) != 1 || Replay(j).Status != Ordered || j.Rx.ID != rx.ID {
		t.Fatalf("%+v", j)
	}
	re := withIDs(goodOrder(), c.ID, rx.ID)
	re.RemakeOf, re.RemakeReason = j.ID, "cannot adapt"
	r, err := b.AddJob(re, today, now)
	if err != nil || r.RemakeOf != j.ID || b.Remakes(j.ID)[0] != r.ID {
		t.Fatalf("remake %v %+v", err, r)
	}
	other := withIDs(goodOrder(), d.ID, "")
	other.RemakeOf, other.RemakeReason = j.ID, "x"
	rxD := addRx(t, b, d, baseRx(), "", "")
	other.RxID = rxD.ID
	if _, err := b.AddJob(other, today, now); err == nil {
		t.Fatal("remake of another customer's job")
	}
}

func TestPhoneNeedsCountry(t *testing.T) {
	b := New()
	if _, err := b.AddCustomer("X Y", "98765 43210", false, now); err == nil {
		t.Fatal("added a customer before the shop's country was set")
	}
}

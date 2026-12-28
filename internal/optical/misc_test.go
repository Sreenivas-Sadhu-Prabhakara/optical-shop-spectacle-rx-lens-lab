package optical

import (
	"strings"
	"testing"
)

// Risk 5: warranty end dates, including month ends.
func TestCoveredThrough(t *testing.T) {
	cases := []struct {
		start  string
		months int
		want   string
	}{
		{"2026-01-15", 12, "2027-01-14"},
		{"2026-01-31", 1, "2026-02-28"},
		{"2028-01-31", 1, "2028-02-29"},
		{"2026-03-31", 1, "2026-04-30"},
		{"2026-03-30", 1, "2026-04-29"},
		{"2026-03-01", 1, "2026-03-31"},
		{"2026-12-28", 6, "2027-06-27"},
		{"2026-08-31", 6, "2027-02-28"},
		{"2024-02-29", 12, "2025-02-28"},
		{"2026-05-10", 24, "2028-05-09"},
	}
	for _, c := range cases {
		if got := CoveredThrough(c.start, c.months); got != c.want {
			t.Errorf("CoveredThrough(%s, %d) = %s want %s", c.start, c.months, got, c.want)
		}
	}
}

func TestWarrantyOn(t *testing.T) {
	if w := WarrantyOn("lens", 12, "", "2026-12-28"); w.State != "not-started" {
		t.Fatalf("uncollected job: %+v", w)
	}
	if w := WarrantyOn("lens", 0, "2026-01-01", "2026-12-28"); w.State != "none" {
		t.Fatalf("no months: %+v", w)
	}
	w := WarrantyOn("lens", 12, "2026-01-15", "2027-01-14")
	if w.State != "covered" || w.DaysLeft != 0 {
		t.Fatalf("last day must still be covered: %+v", w)
	}
	if w := WarrantyOn("frame", 12, "2026-01-15", "2027-01-15"); w.State != "ended" {
		t.Fatalf("day after: %+v", w)
	}
}

func TestNormalisePhone(t *testing.T) {
	good := []struct{ raw, country, want string }{
		{"98765 43210", India, "919876543210"},
		{"098765-43210", India, "919876543210"},
		{"+91 98765 43210", PH, "919876543210"},
		{"919876543210", India, "919876543210"},
		{"0917 123 4567", Philippines, "639171234567"},
		{"9171234567", Philippines, "639171234567"},
		{"+63 917 123 4567", India, "639171234567"},
		{"00971501234567", India, "971501234567"},
	}
	for _, c := range good {
		if got, err := NormalisePhone(c.raw, c.country); err != nil || got != c.want {
			t.Errorf("NormalisePhone(%q,%s) = %q %v want %q", c.raw, c.country, got, err, c.want)
		}
	}
	// shortcut: a 10-digit number starting 9 is a valid mobile shape in both
	// countries, so the shop's country decides; the page shows +91/+63 back.
	if a, _ := NormalisePhone("9171234567", India); a != "919171234567" {
		t.Fatal(a)
	}
	for _, c := range []struct{ raw, country string }{
		{"", India}, {"12345", India}, {"55555 43210", India}, {"0817 123 4567", Philippines},
		{"022 2345 6789", India}, {"98765abc10", India}, {"98765 43210", ""}, {"+91 1234", India},
	} {
		if got, err := NormalisePhone(c.raw, c.country); err == nil {
			t.Errorf("NormalisePhone(%q,%s) = %q, want refusal", c.raw, c.country, got)
		}
	}
}

const PH = Philippines

func TestMessageAndLinks(t *testing.T) {
	if _, err := ReadyMessage("Asha Rao", "J-0001", "  ", ""); err == nil {
		t.Fatal("message without a shop name")
	}
	msg, err := ReadyMessage("Asha Rao", "J-0001", "Clear View Optics", "080 1234")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(msg, "Hello Asha, your spectacles (job J-0001) are ready") || strings.Contains(msg, "SPH") {
		t.Fatalf("%q", msg)
	}
	sms := SMSLink("919876543210", "a b&c+d")
	if sms != "sms:+919876543210?body=a%20b%26c%2Bd" {
		t.Fatalf("%q", sms)
	}
	if wa := WhatsAppLink("919876543210", "a b"); wa != "https://wa.me/919876543210?text=a%20b" {
		t.Fatalf("%q", wa)
	}
}

func goodOrder() OrderInput {
	return OrderInput{CustomerID: "C-0001", RxID: "RX-0001", Eyes: "both", Design: "progressive", Index: "1.60",
		Coatings: []string{"anti-reflective", "hard-coat"}, TintType: "none", FitHeightR: "20", FitHeightL: "19.5",
		FrameDescription: "Acme 5154", FrameColour: "black", FrameSize: "51-21-145", Lab: "City Lens Lab",
		LensWarrantyMonths: "12", FrameWarrantyMonths: "6"}
}

func goodRx(t *testing.T) Rx {
	rx, p, _ := ParseRx(baseRx(), "2026-12-28")
	if len(p) > 0 {
		t.Fatal(p)
	}
	rx.ID = "RX-0001"
	return rx
}

// Risk 2: an order the lab could not make as asked is refused.
func TestCheckOrderRefusals(t *testing.T) {
	rx := goodRx(t)
	if _, _, lm, fm, p := CheckOrder(goodOrder(), rx); len(p) > 0 || lm != 12 || fm != 6 {
		t.Fatalf("good order refused: %v", p)
	}
	noAdd := rx
	noAdd.Right.Add, noAdd.Left.Add = 0, 0
	noNear := rx
	noNear.PD.Near = 0
	noPD := rx
	noPD.PD = PD{}
	cases := map[string]struct {
		mod   func(*OrderInput)
		rx    Rx
		field string
	}{
		"progressive no height": {func(o *OrderInput) { o.FitHeightL = "" }, rx, "fitHeightL"},
		"bifocal no seg height": {func(o *OrderInput) { o.Design = "bifocal"; o.FitHeightR = "" }, rx, "fitHeightR"},
		"progressive no add":    {func(o *OrderInput) {}, noAdd, "design"},
		"near no add":           {func(o *OrderInput) { o.Design = "sv-near" }, noAdd, "design"},
		"near no near pd":       {func(o *OrderInput) { o.Design = "sv-near" }, noNear, "design"},
		"distance no pd":        {func(o *OrderInput) { o.Design = "sv-distance" }, noPD, "design"},
		"placeholder design":    {func(o *OrderInput) { o.Design = "— choose —" }, rx, "design"},
		"unknown index":         {func(o *OrderInput) { o.Index = "1.80" }, rx, "index"},
		"unknown coating":       {func(o *OrderInput) { o.Coatings = []string{"gold"} }, rx, "coatings"},
		"tint no colour":        {func(o *OrderInput) { o.TintType = "solid"; o.TintPercent = "50" }, rx, "tintColour"},
		"tint bad pct":          {func(o *OrderInput) { o.TintType = "gradient"; o.TintColour = "grey"; o.TintPercent = "150" }, rx, "tintPercent"},
		"tint left over":        {func(o *OrderInput) { o.TintColour = "brown" }, rx, "tintType"},
		"no frame":              {func(o *OrderInput) { o.FrameDescription = " " }, rx, "frameDescription"},
		"no lab":                {func(o *OrderInput) { o.Lab = "" }, rx, "lab"},
		"warranty months":       {func(o *OrderInput) { o.LensWarrantyMonths = "1.5" }, rx, "lensWarrantyMonths"},
		"remake no reason":      {func(o *OrderInput) { o.RemakeOf = "J-0001" }, rx, "remakeReason"},
		"height range":          {func(o *OrderInput) { o.FitHeightR = "4" }, rx, "fitHeightR"},
		"no eyes":               {func(o *OrderInput) { o.Eyes = "" }, rx, "eyes"},
	}
	for name, c := range cases {
		o := goodOrder()
		c.mod(&o)
		_, _, _, _, p := CheckOrder(o, c.rx)
		if !strings.Contains(fields(p), c.field) {
			t.Errorf("%s: problems %v, want one on %s", name, p, c.field)
		}
	}
	// A single lens only needs its own eye's height and ADD.
	o := goodOrder()
	o.Eyes, o.FitHeightL = "right", ""
	oneAdd := rx
	oneAdd.Left.Add = 0
	if _, _, _, _, p := CheckOrder(o, oneAdd); len(p) > 0 {
		t.Fatalf("right-only order refused: %v", p)
	}
}

func orderText(t *testing.T, mod func(*OrderInput)) string {
	rx := goodRx(t)
	o := goodOrder()
	mod(&o)
	lens, frame, lm, fm, p := CheckOrder(o, rx)
	if len(p) > 0 {
		t.Fatal(p)
	}
	j := Job{ID: "J-0007", Rx: rx, Lens: lens, Frame: frame, Lab: o.Lab, LensWarrantyMonths: lm, FrameWarrantyMonths: fm, OrderedOn: "2026-12-28"}
	return strings.Join(LabOrder(j, Settings{ShopName: "Clear View Optics"}), "\n")
}

func TestLabOrderProgressive(t *testing.T) {
	txt := orderText(t, func(*OrderInput) {})
	for _, want := range []string{
		"LAB ORDER J-0007", "To lab: City Lens Lab", "Make: BOTH LENSES",
		"examined 2026-12-20 by Optometrist A (8 days before this order)",
		"R (OD)  SPH -2.25  CYL -0.75  AXIS 90  ADD +2.00",
		"L (OS)  SPH -2.00  CYL -0.50  AXIS 180  ADD +2.00",
		"R (OD)  SPH -3.00  CYL +0.75  AXIS 180  (plus cylinder)",
		"L (OS)  SPH -2.50  CYL +0.50  AXIS 90  (plus cylinder)",
		"PD: distance 64.0 mm (binocular), near 61.0 mm",
		"Fitting height: R 20.0 mm, L 19.5 mm",
		"Lens: Progressive, index 1.60", "Coatings: Anti-reflective, Hard coat", "Tint: none",
		"Frame: Acme 5154, black, size 51-21-145", OrderLayoutNote,
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("order lacks %q\n%s", want, txt)
		}
	}
}

// Risk 2: reading glasses must go to the lab at the near power.
func TestLabOrderReadingGlasses(t *testing.T) {
	txt := orderText(t, func(o *OrderInput) { o.Design = "sv-near"; o.FitHeightR, o.FitHeightL = "", "" })
	for _, want := range []string{
		"surface the NEAR power",
		"R (OD)  SPH -0.25  CYL -0.75  AXIS 90  (from distance SPH -2.25 + ADD +2.00)",
		"L (OS)  SPH plano  CYL -0.50  AXIS 180  (from distance SPH -2.00 + ADD +2.00)",
		"PD: near 61.0 mm",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("order lacks %q\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "ADD +2.00  ") || strings.Contains(txt, "SPH -2.25  CYL") {
		t.Errorf("reading order still shows the distance power as the power to make\n%s", txt)
	}
}

func TestLabOrderOneLensAndTint(t *testing.T) {
	txt := orderText(t, func(o *OrderInput) {
		o.Eyes, o.Design, o.FitHeightL = "left", "sv-distance", ""
		o.TintType, o.TintColour, o.TintPercent = "gradient", "grey", "50%"
		o.FrameOwn = true
	})
	for _, want := range []string{"Make: LEFT LENS ONLY", "R (OD)  not made on this order", "L (OS)  SPH -2.00  CYL -0.50  AXIS 180", "Tint: gradient tint, grey, 50%", "customer's own frame"} {
		if !strings.Contains(txt, want) {
			t.Errorf("order lacks %q\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "ADD") {
		t.Errorf("distance order prints an ADD\n%s", txt)
	}
}

func TestNameKeys(t *testing.T) {
	if NameKey("A. Rao") != NameKey("a rao") || NameKey("Room 1") != NameKey("room1") {
		t.Fatal("name keys differ")
	}
	if initialKey("A. Rao") != initialKey("Asha  Rao") || initialKey("Asha") != "" {
		t.Fatal("initial keys")
	}
}

package optical

import (
	"strings"
	"testing"
)

func TestParsePower(t *testing.T) {
	good := map[string]Power{
		"-2.25": -225, "+0.50": 50, "plano": 0, "PL": 0, "0": 0, "+0.00": 0,
		"−1.75": -175, "–3": -300, "+4": 400, "-.25": -25, "+10.5": 1050, " -2.25 D": -225,
	}
	for in, want := range good {
		got, ok, err := ParsePower(in)
		if err != nil || !ok || got != want {
			t.Errorf("ParsePower(%q) = %d %v %v, want %d", in, got, ok, err, want)
		}
	}
	// Risk 1: an unsigned power is refused, never read as plus.
	for _, in := range []string{"2.25", "0.75", "1"} {
		if _, _, err := ParsePower(in); err == nil || !strings.Contains(err.Error(), "no sign") {
			t.Errorf("ParsePower(%q) err = %v, want a no-sign refusal", in, err)
		}
	}
	for _, in := range []string{"-2.10", "+1.33", "-2.125", "abc", "--1", "+1.2.3", "+.", "-225"} {
		if _, _, err := ParsePower(in); err == nil {
			t.Errorf("ParsePower(%q) accepted, want refusal", in)
		}
	}
	if _, ok, err := ParsePower("  "); ok || err != nil {
		t.Errorf("empty power should be absent, got %v %v", ok, err)
	}
}

func TestPowerString(t *testing.T) {
	for p, want := range map[Power]string{-225: "-2.25", 50: "+0.50", 0: "+0.00", -1000: "-10.00", 5: "+0.05"} {
		if got := p.String(); got != want {
			t.Errorf("%d.String() = %q want %q", p, got, want)
		}
	}
	if Power(0).Sphere() != "plano" {
		t.Error("zero sphere should read plano")
	}
}

func TestParseAxis(t *testing.T) {
	for in, want := range map[string]int{"90": 90, "x180": 180, "005": 5, "45°": 45, "1": 1} {
		if got, ok, err := ParseAxis(in); err != nil || !ok || got != want {
			t.Errorf("ParseAxis(%q) = %d %v %v", in, got, ok, err)
		}
	}
	for _, in := range []string{"0", "181", "-5", "90.5", "abc"} {
		if _, _, err := ParseAxis(in); err == nil {
			t.Errorf("ParseAxis(%q) accepted", in)
		}
	}
}

func TestParseMM(t *testing.T) {
	for in, want := range map[string]int{"64": 640, "31.5": 315, "62.0": 620, "18 mm": 180} {
		if got, ok, err := ParseMM(in); err != nil || !ok || got != want {
			t.Errorf("ParseMM(%q) = %d %v %v", in, got, ok, err)
		}
	}
	for _, in := range []string{"64.3", "31.25", "-2", "x"} {
		if _, _, err := ParseMM(in); err == nil {
			t.Errorf("ParseMM(%q) accepted", in)
		}
	}
}

func baseRx() RxInput {
	return RxInput{
		ExamDate: "2026-12-20", Prescriber: "Optometrist A",
		Right: EyeInput{Sph: "-2.25", Cyl: "-0.75", Axis: "90", Add: "+2.00"},
		Left:  EyeInput{Sph: "-2.00", Cyl: "-0.50", Axis: "180", Add: "+2.00"},
		PDBin: "64", PDNear: "61",
	}
}

func fields(ps []Problem) string {
	var f []string
	for _, p := range ps {
		f = append(f, p.Field)
	}
	return strings.Join(f, ",")
}

func TestParseRxGood(t *testing.T) {
	rx, problems, warnings := ParseRx(baseRx(), "2026-12-28")
	if len(problems) > 0 || len(warnings) > 0 {
		t.Fatalf("problems %v warnings %v", problems, warnings)
	}
	if rx.Right != (Eye{Sph: -225, Cyl: -75, Axis: 90, Add: 200}) || rx.Left.Axis != 180 || rx.PD.Binocular != 640 || rx.PD.Near != 610 {
		t.Fatalf("parsed %+v", rx)
	}
}

func TestParseRxRefusals(t *testing.T) {
	cases := map[string]struct {
		mod   func(*RxInput)
		field string
	}{
		"cyl without axis":   {func(r *RxInput) { r.Right.Axis = "" }, "right.axis"},
		"axis without cyl":   {func(r *RxInput) { r.Left.Cyl = "" }, "left.cyl"},
		"empty sphere":       {func(r *RxInput) { r.Right.Sph = "" }, "right.sph"},
		"unsigned sphere":    {func(r *RxInput) { r.Left.Sph = "2.00" }, "left.sph"},
		"negative add":       {func(r *RxInput) { r.Right.Add = "-1.00"; r.Left.Add = "-1.00" }, "right.add"},
		"add one eye":        {func(r *RxInput) { r.Left.Add = "" }, "add"},
		"sphere decimal":     {func(r *RxInput) { r.Right.Sph = "-32.00" }, "right.sph"},
		"future exam":        {func(r *RxInput) { r.ExamDate = "2027-01-02" }, "examDate"},
		"no exam":            {func(r *RxInput) { r.ExamDate = "" }, "examDate"},
		"mono one side":      {func(r *RxInput) { r.PDRight = "32" }, "pdRight"},
		"mono sum mismatch":  {func(r *RxInput) { r.PDRight = "32"; r.PDLeft = "31" }, "pdBinocular"},
		"mono is binocular":  {func(r *RxInput) { r.PDBin = ""; r.PDRight = "64"; r.PDLeft = "64" }, "pdRight"},
		"near wider":         {func(r *RxInput) { r.PDNear = "66" }, "pdNear"},
		"prism without base": {func(r *RxInput) { r.Right.PrismH = "1.00" }, "right.prismH"},
		"prism wrong base":   {func(r *RxInput) { r.Right.PrismV = "1.00"; r.Right.BaseV = "in" }, "right.prismV"},
		"base without prism": {func(r *RxInput) { r.Left.BaseH = "out" }, "left.prismH"},
	}
	for name, c := range cases {
		in := baseRx()
		c.mod(&in)
		_, problems, _ := ParseRx(in, "2026-12-28")
		if !strings.Contains(fields(problems), c.field) {
			t.Errorf("%s: problems %v, want one on %s", name, problems, c.field)
		}
	}
}

func TestParseRxWarnings(t *testing.T) {
	in := baseRx()
	in.Left.Cyl, in.Left.Add = "+0.50", "+2.25"
	_, problems, warnings := ParseRx(in, "2026-12-28")
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if fields(warnings) != "add,cyl" {
		t.Fatalf("warnings %v", warnings)
	}
}

func TestMonocularPD(t *testing.T) {
	in := baseRx()
	in.PDBin, in.PDRight, in.PDLeft = "", "32.5", "31"
	rx, problems, _ := ParseRx(in, "2026-12-28")
	if len(problems) > 0 || rx.PD.Distance() != 635 {
		t.Fatalf("%v %+v", problems, rx.PD)
	}
	if !strings.Contains(rx.PD.Text(), "63.5") {
		t.Fatal(rx.PD.Text())
	}
}

func TestTranspose(t *testing.T) {
	cases := []struct{ in, want Eye }{
		{Eye{Sph: -225, Cyl: -75, Axis: 90}, Eye{Sph: -300, Cyl: 75, Axis: 180}},
		{Eye{Sph: 100, Cyl: 150, Axis: 135}, Eye{Sph: 250, Cyl: -150, Axis: 45}},
		{Eye{Sph: 0, Cyl: -100, Axis: 180}, Eye{Sph: -100, Cyl: 100, Axis: 90}},
		{Eye{Sph: -50, Axis: 0}, Eye{Sph: -50}},
	}
	for _, c := range cases {
		got := c.in.Transposed()
		if got != c.want {
			t.Errorf("Transposed(%+v) = %+v want %+v", c.in, got, c.want)
		}
		if c.in.Cyl != 0 && got.Transposed() != c.in {
			t.Errorf("transposing twice does not give %+v back", c.in)
		}
	}
}

func TestReadBack(t *testing.T) {
	e := Eye{Sph: -225, Cyl: -75, Axis: 90, Add: 200, PrismH: 100, BaseH: "in"}
	want := "SPH -2.25, CYL -0.75 at axis 90° (minus cylinder), ADD +2.00, prism 1.00 base in"
	if got := e.ReadBack(); got != want {
		t.Fatalf("%q", got)
	}
}

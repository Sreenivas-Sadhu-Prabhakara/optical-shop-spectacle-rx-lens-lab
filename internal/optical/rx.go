package optical

import (
	"fmt"
	"strings"
)

// Eye is one eye's line of a spectacle prescription.
type Eye struct {
	Sph    Power  `json:"sph"`
	Cyl    Power  `json:"cyl"`    // 0 = no cylinder
	Axis   int    `json:"axis"`   // 1–180 when Cyl is not 0, otherwise 0
	Add    Power  `json:"add"`    // near addition, 0 = none
	PrismH Power  `json:"prismH"` // horizontal prism, hundredths of a prism dioptre
	BaseH  string `json:"baseH"`  // "in" or "out" when PrismH is set
	PrismV Power  `json:"prismV"` // vertical prism
	BaseV  string `json:"baseV"`  // "up" or "down" when PrismV is set
}

// PD is the pupillary distance in tenths of a millimetre. Either Binocular
// alone, or Right and Left (monocular, which sum to the binocular figure).
type PD struct {
	Binocular int `json:"binocular"`
	Right     int `json:"right"`
	Left      int `json:"left"`
	Near      int `json:"near"` // binocular near PD, 0 if not measured
}

// Distance is the binocular distance PD however it was written.
func (p PD) Distance() int {
	if p.Right > 0 && p.Left > 0 {
		return p.Right + p.Left
	}
	return p.Binocular
}

// Rx is one prescription as recorded. Once saved it is never changed: a
// mistake is put right by a new Rx that names this one in Supersedes.
type Rx struct {
	ID         string `json:"id"`
	CustomerID string `json:"customerId"`
	ExamDate   string `json:"examDate"`   // the date on the slip, as the person states it
	RecordedAt string `json:"recordedAt"` // when it was typed into this tool
	Prescriber string `json:"prescriber"`
	Right      Eye    `json:"right"`
	Left       Eye    `json:"left"`
	PD         PD     `json:"pd"`
	Notes      string `json:"notes"`
	Supersedes string `json:"supersedes,omitempty"` // the Rx this one corrects
	Reason     string `json:"reason,omitempty"`     // why it was corrected
}

// EyeInput is one eye of the form, exactly as typed.
type EyeInput struct {
	Sph    string `json:"sph"`
	Cyl    string `json:"cyl"`
	Axis   string `json:"axis"`
	Add    string `json:"add"`
	PrismH string `json:"prismH"`
	BaseH  string `json:"baseH"`
	PrismV string `json:"prismV"`
	BaseV  string `json:"baseV"`
}

// RxInput is the prescription form as typed.
type RxInput struct {
	ExamDate   string   `json:"examDate"`
	Prescriber string   `json:"prescriber"`
	Right      EyeInput `json:"right"`
	Left       EyeInput `json:"left"`
	PDBin      string   `json:"pdBinocular"`
	PDRight    string   `json:"pdRight"`
	PDLeft     string   `json:"pdLeft"`
	PDNear     string   `json:"pdNear"`
	Notes      string   `json:"notes"`
}

// Problem is one thing wrong with what was typed, tied to the field.
type Problem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Limits this tool will accept. They are sanity bounds to catch a slipped
// decimal point, not clinical limits: a real prescription outside them can be
// written in the notes and taken to the lab by hand.
const (
	MaxSph    Power = 3000
	MaxCyl    Power = 1000
	MinAdd    Power = 25
	MaxAdd    Power = 400
	MaxPrism  Power = 1000
	MinPDBin        = 400
	MaxPDBin        = 850
	MinPDMono       = 200
	MaxPDMono       = 450
)

// ParseRx reads the form into an Rx. Problems block saving; warnings are
// shown beside the read-back for the person to check against the slip.
func ParseRx(in RxInput, today string) (rx Rx, problems, warnings []Problem) {
	add := func(list *[]Problem, field, format string, args ...any) {
		*list = append(*list, Problem{Field: field, Message: fmt.Sprintf(format, args...)})
	}
	rx.Prescriber = strings.TrimSpace(in.Prescriber)
	rx.Notes = strings.TrimSpace(in.Notes)

	if d, err := ParseDate(in.ExamDate); err != nil {
		add(&problems, "examDate", "%v", err)
	} else if d == "" {
		add(&problems, "examDate", "the exam date on the slip is needed: it is how the next visit tells an old Rx from a new one")
	} else if d > today {
		add(&problems, "examDate", "the exam date %s is after today (%s)", d, today)
	} else {
		rx.ExamDate = d
	}

	var adds [2]bool
	for i, side := range []struct {
		name string
		in   EyeInput
		out  *Eye
	}{{"right", in.Right, &rx.Right}, {"left", in.Left, &rx.Left}} {
		label := map[string]string{"right": "Right eye", "left": "Left eye"}[side.name]
		f := func(n string) string { return side.name + "." + n }

		sph, ok, err := ParsePower(side.in.Sph)
		switch {
		case err != nil:
			add(&problems, f("sph"), "%s SPH: %v", label, err)
		case !ok:
			add(&problems, f("sph"), "%s SPH is empty: write plano if the slip says plano or 0", label)
		case sph > MaxSph || sph < -MaxSph:
			add(&problems, f("sph"), "%s SPH %s is outside ±%s: check the decimal point", label, sph, MaxSph.String()[1:])
		default:
			side.out.Sph = sph
		}

		cyl, cylOK, err := ParsePower(side.in.Cyl)
		axis, axisOK, axisErr := ParseAxis(side.in.Axis)
		switch {
		case err != nil:
			add(&problems, f("cyl"), "%s CYL: %v", label, err)
		case cylOK && (cyl > MaxCyl || cyl < -MaxCyl):
			add(&problems, f("cyl"), "%s CYL %s is outside ±%s: check the decimal point", label, cyl, MaxCyl.String()[1:])
		case axisErr != nil:
			add(&problems, f("axis"), "%s: %v", label, axisErr)
		case cyl != 0 && !axisOK:
			add(&problems, f("axis"), "%s has CYL %s but no axis: a cylinder without an axis cannot be made", label, cyl)
		case cyl == 0 && axisOK:
			add(&problems, f("cyl"), "%s has axis %d but no CYL: an axis with no cylinder usually means the CYL was missed", label, axis)
		default:
			side.out.Cyl, side.out.Axis = cyl, axis
		}

		ad, adOK, err := ParsePower(side.in.Add)
		switch {
		case err != nil:
			add(&problems, f("add"), "%s ADD: %v", label, err)
		case adOK && ad < 0:
			add(&problems, f("add"), "%s ADD %s is negative: a near addition is always plus", label, ad)
		case adOK && ad != 0 && (ad < MinAdd || ad > MaxAdd):
			add(&problems, f("add"), "%s ADD %s is outside +0.25 to +4.00", label, ad)
		default:
			side.out.Add = ad
			adds[i] = ad != 0
		}

		for _, pr := range []struct {
			name, raw, base string
			allowed         []string
			power           *Power
			baseOut         *string
		}{
			{"prismH", side.in.PrismH, side.in.BaseH, []string{"in", "out"}, &side.out.PrismH, &side.out.BaseH},
			{"prismV", side.in.PrismV, side.in.BaseV, []string{"up", "down"}, &side.out.PrismV, &side.out.BaseV},
		} {
			p, ok, err := ParsePrism(pr.raw)
			base := strings.ToLower(strings.TrimSpace(pr.base))
			switch {
			case err != nil:
				add(&problems, f(pr.name), "%s prism: %v", label, err)
			case ok && p > MaxPrism:
				add(&problems, f(pr.name), "%s prism %s is above 10: check the decimal point", label, PrismString(p))
			case ok && p != 0 && !contains(pr.allowed, base):
				add(&problems, f(pr.name), "%s prism %s needs a base direction (%s)", label, PrismString(p), strings.Join(pr.allowed, " or "))
			case (!ok || p == 0) && base != "":
				if !contains(pr.allowed, base) {
					add(&problems, f(pr.name), "%s: %q is not a base direction here", label, pr.base)
				} else {
					add(&problems, f(pr.name), "%s has prism base %s but no prism amount", label, base)
				}
			case ok && p != 0:
				*pr.power, *pr.baseOut = p, base
			}
		}
	}
	if adds[0] != adds[1] {
		add(&problems, "add", "ADD is written for one eye only: write it for both eyes, or clear it")
	} else if adds[0] && rx.Right.Add != rx.Left.Add {
		add(&warnings, "add", "ADD differs between the eyes (R %s, L %s): unusual, check the slip", rx.Right.Add, rx.Left.Add)
	}
	if rx.Right.Cyl != 0 && rx.Left.Cyl != 0 && (rx.Right.Cyl > 0) != (rx.Left.Cyl > 0) {
		add(&warnings, "cyl", "one eye is written in plus cylinder and the other in minus: prescribers rarely mix them, check the signs on the slip")
	}

	pdProblems := parsePD(in, &rx.PD)
	problems = append(problems, pdProblems...)
	return rx, problems, warnings
}

func parsePD(in RxInput, out *PD) (problems []Problem) {
	bin, binOK, err := ParseMM(in.PDBin)
	if err != nil {
		problems = append(problems, Problem{"pdBinocular", "PD: " + err.Error()})
	}
	r, rOK, errR := ParseMM(in.PDRight)
	if errR != nil {
		problems = append(problems, Problem{"pdRight", "right PD: " + errR.Error()})
	}
	l, lOK, errL := ParseMM(in.PDLeft)
	if errL != nil {
		problems = append(problems, Problem{"pdLeft", "left PD: " + errL.Error()})
	}
	near, nearOK, errN := ParseMM(in.PDNear)
	if errN != nil {
		problems = append(problems, Problem{"pdNear", "near PD: " + errN.Error()})
	}
	if len(problems) > 0 {
		return problems
	}
	switch {
	case rOK != lOK:
		problems = append(problems, Problem{"pdRight", "monocular PD needs both the right and the left figure"})
	case rOK && (r < MinPDMono || r > MaxPDMono || l < MinPDMono || l > MaxPDMono):
		problems = append(problems, Problem{"pdRight", fmt.Sprintf("monocular PD %s / %s mm is outside %s–%s mm: check it is not the binocular figure", MM(r), MM(l), MM(MinPDMono), MM(MaxPDMono))})
	case binOK && (bin < MinPDBin || bin > MaxPDBin):
		problems = append(problems, Problem{"pdBinocular", fmt.Sprintf("PD %s mm is outside %s–%s mm", MM(bin), MM(MinPDBin), MM(MaxPDBin))})
	case binOK && rOK && r+l != bin:
		problems = append(problems, Problem{"pdBinocular", fmt.Sprintf("PD %s mm does not equal right %s + left %s = %s mm: one of them is wrong", MM(bin), MM(r), MM(l), MM(r+l))})
	}
	if len(problems) > 0 {
		return problems
	}
	if rOK {
		out.Right, out.Left = r, l
	}
	if binOK {
		out.Binocular = bin
	}
	if nearOK {
		if out.Distance() > 0 && near > out.Distance() {
			return append(problems, Problem{"pdNear", fmt.Sprintf("near PD %s mm is wider than the distance PD %s mm: the two are probably swapped", MM(near), MM(out.Distance()))})
		}
		if near < MinPDBin-50 || near > MaxPDBin {
			return append(problems, Problem{"pdNear", fmt.Sprintf("near PD %s mm is outside %s–%s mm", MM(near), MM(MinPDBin-50), MM(MaxPDBin))})
		}
		out.Near = near
	}
	return problems
}

// ParsePrism reads a prism amount in prism dioptres, in quarter steps, with
// no sign: the direction is the base.
func ParsePrism(raw string) (Power, bool, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false, nil
	}
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "−") {
		return 0, true, fmt.Errorf("%q: prism has no sign, the base gives its direction", s)
	}
	p, _, err := ParsePower("+" + strings.TrimPrefix(s, "+"))
	return p, true, err
}

// PrismString writes a prism amount without a sign: 1.50.
func PrismString(p Power) string { return p.String()[1:] }

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Transposed gives the same lens written in the other cylinder form: sphere
// plus cylinder, cylinder with its sign changed, axis turned 90 degrees.
func (e Eye) Transposed() Eye {
	if e.Cyl == 0 {
		return e
	}
	t := e
	t.Sph = e.Sph + e.Cyl
	t.Cyl = -e.Cyl
	t.Axis = e.Axis + 90
	if t.Axis > 180 {
		t.Axis -= 180
	}
	return t
}

// CylForm says how the cylinder is written: "minus", "plus" or "none".
func (e Eye) CylForm() string {
	switch {
	case e.Cyl < 0:
		return "minus"
	case e.Cyl > 0:
		return "plus"
	}
	return "none"
}

// ReadBack says one eye in words, for the person to check against the slip
// before saving.
func (e Eye) ReadBack() string {
	parts := []string{"SPH " + e.Sph.Sphere()}
	if e.Cyl != 0 {
		parts = append(parts, fmt.Sprintf("CYL %s at axis %d° (%s cylinder)", e.Cyl, e.Axis, e.CylForm()))
	} else {
		parts = append(parts, "no cylinder")
	}
	if e.Add != 0 {
		parts = append(parts, "ADD "+e.Add.String())
	}
	if e.PrismH != 0 {
		parts = append(parts, fmt.Sprintf("prism %s base %s", PrismString(e.PrismH), e.BaseH))
	}
	if e.PrismV != 0 {
		parts = append(parts, fmt.Sprintf("prism %s base %s", PrismString(e.PrismV), e.BaseV))
	}
	return strings.Join(parts, ", ")
}

// PDText says the PD in words.
func (p PD) Text() string {
	var s string
	switch {
	case p.Right > 0:
		s = fmt.Sprintf("distance %s mm (right %s, left %s, monocular)", MM(p.Distance()), MM(p.Right), MM(p.Left))
	case p.Binocular > 0:
		s = fmt.Sprintf("distance %s mm (binocular)", MM(p.Binocular))
	default:
		s = "distance PD not recorded"
	}
	if p.Near > 0 {
		s += fmt.Sprintf(", near %s mm", MM(p.Near))
	}
	return s
}

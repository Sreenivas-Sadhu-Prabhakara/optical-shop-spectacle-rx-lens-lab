package optical

import (
	"fmt"
	"strconv"
	"strings"
)

// Option is one choice in a fixed list: the value stored and the words shown.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// The fixed lists. A value not in its list is refused by the server, so a
// placeholder or a tampered form can never reach a lab order.
var (
	Designs = []Option{
		{"sv-distance", "Single vision, distance"},
		{"sv-near", "Single vision, reading (near)"},
		{"bifocal", "Bifocal"},
		{"progressive", "Progressive"},
	}
	Indices = []Option{
		{"1.50", "1.50"}, {"1.53", "1.53"}, {"1.56", "1.56"}, {"1.59", "1.59"},
		{"1.60", "1.60"}, {"1.67", "1.67"}, {"1.74", "1.74"},
	}
	Coatings = []Option{
		{"hard-coat", "Hard coat (scratch resistant)"},
		{"anti-reflective", "Anti-reflective"},
		{"blue-filter", "Blue-light filter"},
		{"uv", "UV filter"},
		{"photochromic", "Photochromic"},
		{"hydrophobic", "Water-repellent top coat"},
	}
	TintTypes = []Option{{"none", "No tint"}, {"solid", "Solid tint"}, {"gradient", "Gradient tint"}}
	EyeSets   = []Option{{"both", "Both lenses"}, {"right", "Right lens only"}, {"left", "Left lens only"}}
)

func label(list []Option, value string) string {
	for _, o := range list {
		if o.Value == value {
			return o.Label
		}
	}
	return ""
}

// Lens is what the lab is asked to make.
type Lens struct {
	Eyes        string   `json:"eyes"`
	Design      string   `json:"design"`
	Index       string   `json:"index"`
	Material    string   `json:"material"`
	Coatings    []string `json:"coatings"`
	TintType    string   `json:"tintType"`
	TintColour  string   `json:"tintColour"`
	TintPercent int      `json:"tintPercent"`
	FitHeightR  int      `json:"fitHeightR"` // tenths of a mm; fitting height (progressive) or segment height (bifocal)
	FitHeightL  int      `json:"fitHeightL"`
}

// Frame is the frame the lenses go into.
type Frame struct {
	Description string `json:"description"`
	Colour      string `json:"colour"`
	Size        string `json:"size"`
	Own         bool   `json:"own"` // the customer's own frame
}

// MakesRight and MakesLeft say which lenses the order is for.
func (l Lens) MakesRight() bool { return l.Eyes != "left" }
func (l Lens) MakesLeft() bool  { return l.Eyes != "right" }

// NeedsAdd says whether the design uses the near addition.
func (l Lens) NeedsAdd() bool { return l.Design != "sv-distance" }

// OrderInput is the order form as typed.
type OrderInput struct {
	CustomerID          string   `json:"customerId"`
	RxID                string   `json:"rxId"`
	Eyes                string   `json:"eyes"`
	Design              string   `json:"design"`
	Index               string   `json:"index"`
	Material            string   `json:"material"`
	Coatings            []string `json:"coatings"`
	TintType            string   `json:"tintType"`
	TintColour          string   `json:"tintColour"`
	TintPercent         string   `json:"tintPercent"`
	FitHeightR          string   `json:"fitHeightR"`
	FitHeightL          string   `json:"fitHeightL"`
	FrameDescription    string   `json:"frameDescription"`
	FrameColour         string   `json:"frameColour"`
	FrameSize           string   `json:"frameSize"`
	FrameOwn            bool     `json:"frameOwn"`
	Lab                 string   `json:"lab"`
	LensWarrantyMonths  string   `json:"lensWarrantyMonths"`
	FrameWarrantyMonths string   `json:"frameWarrantyMonths"`
	RemakeOf            string   `json:"remakeOf"`
	RemakeReason        string   `json:"remakeReason"`
	Notes               string   `json:"notes"`
}

// CheckOrder reads the order form against the prescription it is for and
// refuses an order the lab could not make as asked: a progressive with no
// fitting height, reading glasses with no ADD, a cylinder lens with no axis
// (the Rx check already refuses that one).
func CheckOrder(in OrderInput, rx Rx) (lens Lens, frame Frame, lensMonths, frameMonths int, problems []Problem) {
	add := func(field, format string, args ...any) {
		problems = append(problems, Problem{Field: field, Message: fmt.Sprintf(format, args...)})
	}
	lens.Eyes = strings.TrimSpace(in.Eyes)
	if label(EyeSets, lens.Eyes) == "" {
		add("eyes", "choose which lenses to make")
	}
	lens.Design = strings.TrimSpace(in.Design)
	if label(Designs, lens.Design) == "" {
		add("design", "choose a lens design")
	}
	lens.Index = strings.TrimSpace(in.Index)
	if label(Indices, lens.Index) == "" {
		add("index", "choose a lens index")
	}
	lens.Material = strings.TrimSpace(in.Material)
	seen := map[string]bool{}
	for _, c := range in.Coatings {
		if label(Coatings, c) == "" {
			add("coatings", "%q is not a coating this tool knows: write it in the notes", c)
			continue
		}
		if !seen[c] {
			seen[c] = true
			lens.Coatings = append(lens.Coatings, c)
		}
	}
	lens.TintType = strings.TrimSpace(in.TintType)
	if lens.TintType == "" {
		lens.TintType = "none"
	}
	lens.TintColour = strings.TrimSpace(in.TintColour)
	pct := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(in.TintPercent), "%"))
	switch {
	case label(TintTypes, lens.TintType) == "":
		add("tintType", "choose a tint, or No tint")
	case lens.TintType == "none":
		if lens.TintColour != "" || pct != "" {
			add("tintType", "a tint colour or depth is filled in but the tint is set to No tint: choose the tint, or clear them")
		}
	default:
		if lens.TintColour == "" {
			add("tintColour", "a tint needs a colour")
		}
		n, err := strconv.Atoi(pct)
		if err != nil || n < 1 || n > 100 {
			add("tintPercent", "tint depth must be a whole percentage from 1 to 100")
		} else {
			lens.TintPercent = n
		}
	}

	for _, h := range []struct {
		field, raw, eye string
		makes           bool
		out             *int
	}{
		{"fitHeightR", in.FitHeightR, "right", lens.MakesRight(), &lens.FitHeightR},
		{"fitHeightL", in.FitHeightL, "left", lens.MakesLeft(), &lens.FitHeightL},
	} {
		v, ok, err := ParseMM(h.raw)
		name := "fitting height"
		if lens.Design == "bifocal" {
			name = "segment height"
		}
		switch {
		case err != nil:
			add(h.field, "%s %s: %v", h.eye, name, err)
		case !ok && h.makes && (lens.Design == "progressive" || lens.Design == "bifocal"):
			add(h.field, "a %s lens needs the %s %s, measured on the frame", lens.Design, h.eye, name)
		case ok && (v < 80 || v > 400):
			add(h.field, "%s %s %s mm is outside 8 to 40 mm", h.eye, name, MM(v))
		case ok && h.makes:
			*h.out = v
		}
	}

	if lens.NeedsAdd() {
		if (lens.MakesRight() && rx.Right.Add == 0) || (lens.MakesLeft() && rx.Left.Add == 0) {
			add("design", "%s needs an ADD and the prescription %s has none: choose single vision distance, or record a corrected Rx", strings.ToLower(label(Designs, lens.Design)), rx.ID)
		}
	}
	if lens.Design == "sv-near" {
		if rx.PD.Near == 0 {
			add("design", "reading glasses need a near PD and prescription %s has none: record a corrected Rx with the near PD", rx.ID)
		}
	} else if rx.PD.Distance() == 0 {
		add("design", "prescription %s has no distance PD: the lab cannot centre the lenses without it", rx.ID)
	}

	frame.Description = strings.TrimSpace(in.FrameDescription)
	frame.Colour = strings.TrimSpace(in.FrameColour)
	frame.Size = strings.TrimSpace(in.FrameSize)
	frame.Own = in.FrameOwn
	if frame.Description == "" {
		add("frameDescription", "describe the frame (brand and model, or the customer's own frame)")
	}
	if strings.TrimSpace(in.Lab) == "" {
		add("lab", "name the lab the order goes to")
	}
	var err error
	if lensMonths, err = months(in.LensWarrantyMonths); err != nil {
		add("lensWarrantyMonths", "lens warranty: %v", err)
	}
	if frameMonths, err = months(in.FrameWarrantyMonths); err != nil {
		add("frameWarrantyMonths", "frame warranty: %v", err)
	}
	if strings.TrimSpace(in.RemakeOf) != "" && strings.TrimSpace(in.RemakeReason) == "" {
		add("remakeReason", "a remake needs its reason (wrong power, scratched, customer cannot adapt …)")
	}
	return lens, frame, lensMonths, frameMonths, problems
}

func months(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 60 {
		return 0, fmt.Errorf("%q is not a whole number of months from 0 to 60", s)
	}
	return n, nil
}

// NearEye is the power the lab surfaces for reading-only single vision: the
// distance sphere plus the ADD, cylinder and axis unchanged.
func NearEye(e Eye) Eye {
	n := e
	n.Sph = e.Sph + e.Add
	n.Add = 0
	return n
}

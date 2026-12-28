package optical

import (
	"fmt"
	"strings"
)

// This file is the one place the lab order's layout lives. It is this tool's
// own working layout: no regulator or lab association prescribes it. If your
// lab has its own order form, check every field against it the first time.

// OrderLayoutNote is printed on every order and shown beside it in the page.
const OrderLayoutNote = "Layout: this tool's own working layout, not a form any lab or regulator prescribes. Check it against your lab's own order form."

// LabOrder writes the order as plain text lines, for printing, copying into a
// message to the lab, or reading out on the phone. Every value is labelled, so
// a line that wraps on a small screen still reads right.
func LabOrder(j Job, s Settings) []string {
	rx := j.Rx
	var out []string
	w := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }

	w("LAB ORDER %s", j.ID)
	if s.ShopName != "" {
		w("From: %s %s", s.ShopName, s.ShopPhone)
	}
	w("To lab: %s", j.Lab)
	w("Ordered on: %s", j.OrderedOn)
	if j.RemakeOf != "" {
		w("REMAKE of job %s. Reason: %s", j.RemakeOf, j.RemakeReason)
	}
	w("Make: %s", strings.ToUpper(label(EyeSets, j.Lens.Eyes)))
	w("")
	w("Prescription %s, examined %s%s (%d days before this order)", rx.ID, rx.ExamDate, by(rx.Prescriber), DaysBetween(rx.ExamDate, j.OrderedOn))

	near := j.Lens.Design == "sv-near"
	if near {
		w("READING GLASSES: surface the NEAR power below (distance SPH + ADD). Do not make the distance power.")
	}
	eyes := []struct {
		tag   string
		e     Eye
		makes bool
	}{{"R (OD)", rx.Right, j.Lens.MakesRight()}, {"L (OS)", rx.Left, j.Lens.MakesLeft()}}
	for _, x := range eyes {
		if !x.makes {
			w("%s  not made on this order", x.tag)
			continue
		}
		e := x.e
		if near {
			e = NearEye(x.e)
		}
		line := x.tag + "  " + eyeLine(e, j.Lens.NeedsAdd() && !near)
		if near {
			line += fmt.Sprintf("  (from distance SPH %s + ADD %s)", x.e.Sph.Sphere(), x.e.Add)
		}
		w("%s", line)
	}
	if !near && (rx.Right.Cyl != 0 || rx.Left.Cyl != 0) {
		w("Cross-check, the same lenses in the other cylinder form:")
		for _, x := range eyes {
			if x.makes && x.e.Cyl != 0 {
				t := x.e.Transposed()
				w("%s  SPH %s  CYL %s  AXIS %d  (%s cylinder)", x.tag, t.Sph.Sphere(), t.Cyl, t.Axis, t.CylForm())
			}
		}
	}
	if near {
		w("PD: near %s mm", MM(rx.PD.Near))
	} else {
		w("PD: %s", rx.PD.Text())
	}
	switch j.Lens.Design {
	case "progressive":
		w("Fitting height: %s", heights(j.Lens))
	case "bifocal":
		w("Segment height: %s", heights(j.Lens))
	default:
		if j.Lens.FitHeightR > 0 || j.Lens.FitHeightL > 0 {
			w("Optical centre height: %s", heights(j.Lens))
		}
	}
	w("")
	lensLine := fmt.Sprintf("Lens: %s, index %s", label(Designs, j.Lens.Design), j.Lens.Index)
	if j.Lens.Material != "" {
		lensLine += ", " + j.Lens.Material
	}
	w("%s", lensLine)
	if len(j.Lens.Coatings) == 0 {
		w("Coatings: none")
	} else {
		var names []string
		for _, c := range j.Lens.Coatings {
			names = append(names, label(Coatings, c))
		}
		w("Coatings: %s", strings.Join(names, ", "))
	}
	if j.Lens.TintType == "none" {
		w("Tint: none")
	} else {
		w("Tint: %s, %s, %d%%", strings.ToLower(label(TintTypes, j.Lens.TintType)), j.Lens.TintColour, j.Lens.TintPercent)
	}
	frame := "Frame: " + j.Frame.Description
	if j.Frame.Colour != "" {
		frame += ", " + j.Frame.Colour
	}
	if j.Frame.Size != "" {
		frame += ", size " + j.Frame.Size
	}
	if j.Frame.Own {
		frame += " (customer's own frame: handle with care)"
	}
	w("%s", frame)
	if rx.Notes != "" {
		w("Prescription notes: %s", rx.Notes)
	}
	if j.Notes != "" {
		w("Order notes: %s", j.Notes)
	}
	w("")
	w("%s", OrderLayoutNote)
	return out
}

func eyeLine(e Eye, withAdd bool) string {
	parts := []string{"SPH " + e.Sph.Sphere()}
	if e.Cyl != 0 {
		parts = append(parts, "CYL "+e.Cyl.String(), fmt.Sprintf("AXIS %d", e.Axis))
	} else {
		parts = append(parts, "CYL none")
	}
	if withAdd {
		parts = append(parts, "ADD "+e.Add.String())
	}
	if e.PrismH != 0 {
		parts = append(parts, fmt.Sprintf("PRISM %s BASE %s", PrismString(e.PrismH), strings.ToUpper(e.BaseH)))
	}
	if e.PrismV != 0 {
		parts = append(parts, fmt.Sprintf("PRISM %s BASE %s", PrismString(e.PrismV), strings.ToUpper(e.BaseV)))
	}
	return strings.Join(parts, "  ")
}

func heights(l Lens) string {
	var parts []string
	if l.MakesRight() {
		parts = append(parts, "R "+MM(l.FitHeightR)+" mm")
	}
	if l.MakesLeft() {
		parts = append(parts, "L "+MM(l.FitHeightL)+" mm")
	}
	return strings.Join(parts, ", ")
}

func by(prescriber string) string {
	if prescriber == "" {
		return ""
	}
	return " by " + prescriber
}

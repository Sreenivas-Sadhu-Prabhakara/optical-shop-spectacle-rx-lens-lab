package optical

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Job statuses, in the order a job moves through them.
const (
	Ordered   = "ordered"
	AtLab     = "at-lab"
	Fitted    = "fitted"
	Ready     = "ready"
	Collected = "collected"
	Cancelled = "cancelled"
)

// Statuses are the job statuses with the words shown for each.
var Statuses = []Option{
	{Ordered, "Ordered"}, {AtLab, "At the lab"}, {Fitted, "Fitted"},
	{Ready, "Ready for collection"}, {Collected, "Collected"}, {Cancelled, "Cancelled"},
}

var rank = map[string]int{Ordered: 0, AtLab: 1, Fitted: 2, Ready: 3, Collected: 4}

// Event kinds in a job's log.
const (
	KindStatus  = "status"
	KindVoid    = "void"    // takes back an earlier entry, which stays in the log marked void
	KindMessage = "message" // the person marked the ready message as sent
)

// Event is one entry in a job's log. Entries are only ever appended.
type Event struct {
	Seq     int    `json:"seq"`
	Kind    string `json:"kind"`
	Status  string `json:"status,omitempty"`
	On      string `json:"on,omitempty"` // the day it happened, as the person states it
	At      string `json:"at"`           // when it was recorded in this tool
	Note    string `json:"note,omitempty"`
	Checked bool   `json:"checked,omitempty"` // ready: lenses checked against the order
	Voids   int    `json:"voids,omitempty"`
	Channel string `json:"channel,omitempty"` // message: sms, whatsapp, call
}

// Job is one order to a lab. Rx is a copy of the prescription as it stood
// when the order was made, so a later correction cannot change what this
// order asked for.
type Job struct {
	ID                  string  `json:"id"`
	CustomerID          string  `json:"customerId"`
	Rx                  Rx      `json:"rx"`
	Lens                Lens    `json:"lens"`
	Frame               Frame   `json:"frame"`
	Lab                 string  `json:"lab"`
	LensWarrantyMonths  int     `json:"lensWarrantyMonths"`
	FrameWarrantyMonths int     `json:"frameWarrantyMonths"`
	RemakeOf            string  `json:"remakeOf,omitempty"`
	RemakeReason        string  `json:"remakeReason,omitempty"`
	Notes               string  `json:"notes"`
	OrderedOn           string  `json:"orderedOn"`
	CreatedAt           string  `json:"createdAt"`
	Events              []Event `json:"events"`
}

// State is a job's position, worked out by replaying its log.
type State struct {
	Status      string   `json:"status"`
	StatusLabel string   `json:"statusLabel"`
	StatusOn    string   `json:"statusOn"`
	CollectedOn string   `json:"collectedOn,omitempty"`
	MessageSent *Event   `json:"messageSent,omitempty"`
	Voided      []int    `json:"voided"`
	Warnings    []string `json:"warnings"`
	// LastStep is the entry a take-back would void: the latest status step
	// after the order itself, 0 if there is none.
	LastStep   int `json:"lastStep"`
	lastStatus int
}

// Replay works the state out from the log. It sorts by sequence first, so
// the order the entries happen to be stored in does not matter, and a void
// recorded late takes back its entry exactly as if it had come at once.
func Replay(j Job) State {
	events := append([]Event(nil), j.Events...)
	sort.Slice(events, func(a, b int) bool { return events[a].Seq < events[b].Seq })
	voided := map[int]bool{}
	for _, e := range events {
		if e.Kind == KindVoid {
			voided[e.Voids] = true
		}
	}
	s := State{Voided: []int{}, Warnings: []string{}}
	for _, e := range events {
		if voided[e.Seq] {
			s.Voided = append(s.Voided, e.Seq)
			continue
		}
		switch e.Kind {
		case KindStatus:
			s.Status, s.StatusOn, s.lastStatus = e.Status, e.On, e.Seq
			if e.Status == Ready {
				s.MessageSent = nil // a message for an earlier, taken-back ready does not tell them about this one
			}
			if e.Status == Collected {
				s.CollectedOn = e.On
			}
		case KindMessage:
			ev := e
			s.MessageSent = &ev
		}
	}
	if s.Status != Collected {
		s.CollectedOn = ""
	}
	s.StatusLabel = label(Statuses, s.Status)
	if s.Status != Ordered {
		s.LastStep = s.lastStatus
	}
	if s.MessageSent != nil && s.Status != Ready && s.Status != Collected {
		s.Warnings = append(s.Warnings, fmt.Sprintf("The customer was told the glasses were ready (marked sent on %s by %s), but the job is now %q. Tell them before they come in.", s.MessageSent.On, label(Channels, s.MessageSent.Channel), s.StatusLabel))
	}
	return s
}

// EventInput is a request to add to a job's log.
type EventInput struct {
	Kind    string `json:"kind"`
	Status  string `json:"status"`
	On      string `json:"on"`
	Note    string `json:"note"`
	Checked bool   `json:"checked"`
	Voids   int    `json:"voids"`
	Channel string `json:"channel"`
}

// Channels a ready message can be marked as sent by.
var Channels = []Option{{"sms", "SMS"}, {"whatsapp", "WhatsApp"}, {"call", "Phone call"}}

// Append adds an entry to the job's log after checking it makes sense. It
// never changes or removes an entry already there. today is the shop's date;
// now is the recording time.
func Append(j *Job, in EventInput, today, now string) (Event, error) {
	s := Replay(*j)
	e := Event{Seq: nextSeq(j), Kind: in.Kind, At: now, Note: strings.TrimSpace(in.Note)}
	on, err := ParseDate(in.On)
	if err != nil {
		return Event{}, err
	}
	if on == "" {
		on = today
	}
	if on > today {
		return Event{}, fmt.Errorf("%s is after today (%s): record it on the day it happens", on, today)
	}
	e.On = on

	switch in.Kind {
	case KindStatus:
		to := in.Status
		if label(Statuses, to) == "" || to == Ordered {
			return Event{}, fmt.Errorf("%q is not a status a job can move to", to)
		}
		if s.Status == Collected || s.Status == Cancelled {
			return Event{}, fmt.Errorf("job %s is %s and closed: to make the glasses again, open a remake", j.ID, strings.ToLower(s.StatusLabel))
		}
		if on < s.StatusOn {
			return Event{}, fmt.Errorf("%s is before the job became %q on %s", on, s.StatusLabel, s.StatusOn)
		}
		switch to {
		case Cancelled:
			if e.Note == "" {
				return Event{}, errors.New("say why the job is cancelled")
			}
		default:
			if rank[to] <= rank[s.Status] {
				return Event{}, fmt.Errorf("job %s is already %q: a job only moves forward. If a step was recorded by mistake, take it back; if the lenses must be made again, open a remake", j.ID, s.StatusLabel)
			}
			if to == Ready && !in.Checked {
				return Event{}, errors.New("before marking ready, check the finished lenses against the order (power, axis, PD, fitting height) and tick that you did")
			}
			if to == Collected && s.Status != Ready {
				return Event{}, fmt.Errorf("job %s is %q, not ready: mark it ready (after checking the lenses) before it is collected", j.ID, s.StatusLabel)
			}
		}
		e.Status, e.Checked = to, to == Ready && in.Checked
	case KindVoid:
		if e.Note == "" {
			return Event{}, errors.New("say why the entry is being taken back")
		}
		target, found := Event{}, false
		for _, x := range j.Events {
			if x.Seq == in.Voids {
				target, found = x, true
			}
		}
		switch {
		case !found:
			return Event{}, fmt.Errorf("job %s has no entry %d", j.ID, in.Voids)
		case target.Kind == KindVoid:
			return Event{}, errors.New("a take-back cannot itself be taken back: record the step again instead")
		case contains2(s.Voided, target.Seq):
			return Event{}, fmt.Errorf("entry %d is already taken back", target.Seq)
		case target.Kind == KindStatus && target.Status == Ordered:
			return Event{}, errors.New("the order itself cannot be taken back: cancel the job instead, with a reason")
		case target.Kind == KindStatus && target.Seq != s.lastStatus:
			return Event{}, fmt.Errorf("only the latest step can be taken back, and entry %d is not it", target.Seq)
		}
		e.Voids, e.On = target.Seq, today
	case KindMessage:
		if s.Status != Ready {
			return Event{}, fmt.Errorf("job %s is %q: a ready message can only be marked sent while the job is ready", j.ID, s.StatusLabel)
		}
		if label(Channels, in.Channel) == "" {
			return Event{}, errors.New("say how the customer was told: SMS, WhatsApp or a phone call")
		}
		e.Channel = in.Channel
	default:
		return Event{}, fmt.Errorf("%q is not a kind of entry", in.Kind)
	}
	j.Events = append(j.Events, e)
	return e, nil
}

func nextSeq(j *Job) int {
	n := 0
	for _, e := range j.Events {
		if e.Seq > n {
			n = e.Seq
		}
	}
	return n + 1
}

func contains2(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

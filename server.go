package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/optical-shop-spectacle-rx-lens-lab/internal/optical"
)

const maxBodyBytes = 1 << 20

// Server wires the local web interface and the JSON API over one Store. The
// interface is served from the binary and talks to /api on the same loopback
// address. There is no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	clock func() time.Time
}

// NewServer builds the router. clock is nil in use and fixed in tests.
func NewServer(store *Store, ui fs.FS, clock func() time.Time) *Server {
	if clock == nil {
		clock = time.Now
	}
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), clock: clock}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	s.mux.HandleFunc("GET /api/customers", s.handleCustomers)
	s.mux.HandleFunc("POST /api/customers", s.handleAddCustomer)
	s.mux.HandleFunc("PUT /api/customers", s.handleUpdateCustomer)
	s.mux.HandleFunc("GET /api/customer", s.handleCustomer)
	s.mux.HandleFunc("POST /api/rx/check", s.handleRxCheck)
	s.mux.HandleFunc("POST /api/rx", s.handleAddRx)
	s.mux.HandleFunc("POST /api/jobs/check", s.handleJobCheck)
	s.mux.HandleFunc("POST /api/jobs", s.handleAddJob)
	s.mux.HandleFunc("GET /api/jobs", s.handleJobs)
	s.mux.HandleFunc("GET /api/job", s.handleJob)
	s.mux.HandleFunc("POST /api/job/event", s.handleEvent)
}

// today is the shop's calendar date, taken at the moment of each request so
// a page left open overnight does not keep offering yesterday.
func (s *Server) today() string { return s.clock().Format("2006-01-02") }
func (s *Server) now() string   { return s.clock().UTC().Format(time.RFC3339) }

// ---------- state and settings ----------

type stateResponse struct {
	Today     string           `json:"today"`
	DataFile  string           `json:"dataFile"`
	Settings  optical.Settings `json:"settings"`
	Counts    map[string]int   `json:"counts"`
	Customers int              `json:"customers"`
	Options   map[string]any   `json:"options"`
	Layout    string           `json:"layoutNote"`
	Countries []optical.Option `json:"countries"`
	Statuses  []optical.Option `json:"statuses"`
	Channels  []optical.Option `json:"channels"`
	Labs      []string         `json:"labs"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today: s.today(), DataFile: s.store.Path(), Counts: map[string]int{}, Layout: optical.OrderLayoutNote,
		Options: map[string]any{
			"designs": optical.Designs, "indices": optical.Indices, "coatings": optical.Coatings,
			"tintTypes": optical.TintTypes, "eyeSets": optical.EyeSets,
		},
		Countries: []optical.Option{{Value: optical.India, Label: "India (+91)"}, {Value: optical.Philippines, Label: "Philippines (+63)"}},
		Statuses:  optical.Statuses, Channels: optical.Channels, Labs: []string{},
	}
	s.store.Read(func(b *optical.Book) {
		out.Settings = b.Settings
		out.Customers = len(b.Customers)
		seen := map[string]bool{}
		for _, j := range b.Jobs {
			out.Counts[optical.Replay(j).Status]++
			if k := optical.NameKey(j.Lab); !seen[k] {
				seen[k] = true
				out.Labs = append(out.Labs, j.Lab)
			}
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in optical.Settings
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in.ShopName, in.ShopPhone = strings.TrimSpace(in.ShopName), strings.TrimSpace(in.ShopPhone)
	if in.Country != optical.India && in.Country != optical.Philippines {
		writeError(w, http.StatusBadRequest, errors.New("choose the shop's country: it decides how a local mobile number is read"))
		return
	}
	if in.ShopName == "" {
		writeError(w, http.StatusBadRequest, errors.New("the shop name is needed: it goes on every lab order and message"))
		return
	}
	err := s.store.Write(func(b *optical.Book) error { b.Settings = in; return nil })
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

// ---------- customers ----------

type customerRow struct {
	optical.Customer
	PhoneDisplay string `json:"phoneDisplay"`
	Rxs          int    `json:"rxs"`
	Jobs         int    `json:"jobs"`
}

func row(b *optical.Book, c optical.Customer) customerRow {
	out := customerRow{Customer: c, PhoneDisplay: optical.PhoneDisplay(c.Phone)}
	for _, rx := range b.Prescriptions {
		if rx.CustomerID == c.ID {
			out.Rxs++
		}
	}
	for _, j := range b.Jobs {
		if j.CustomerID == c.ID {
			out.Jobs++
		}
	}
	return out
}

func (s *Server) handleCustomers(w http.ResponseWriter, r *http.Request) {
	out := []customerRow{}
	s.store.Read(func(b *optical.Book) {
		for _, c := range b.Search(r.URL.Query().Get("q")) {
			out = append(out, row(b, c))
		}
	})
	writeJSON(w, http.StatusOK, out)
}

type customerInput struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Phone            string `json:"phone"`
	ConfirmDifferent bool   `json:"confirmDifferent"`
}

func (s *Server) handleAddCustomer(w http.ResponseWriter, r *http.Request) {
	s.saveCustomer(w, r, false)
}

func (s *Server) handleUpdateCustomer(w http.ResponseWriter, r *http.Request) {
	s.saveCustomer(w, r, true)
}

func (s *Server) saveCustomer(w http.ResponseWriter, r *http.Request, update bool) {
	var in customerInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved optical.Customer
	err := s.store.Write(func(b *optical.Book) error {
		var err error
		if update {
			saved, err = b.UpdateCustomer(in.ID, in.Name, in.Phone, in.ConfirmDifferent, s.now())
		} else {
			saved, err = b.AddCustomer(in.Name, in.Phone, in.ConfirmDifferent, s.now())
		}
		return err
	})
	var la *optical.ErrLookAlike
	if errors.As(err, &la) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "lookAlikes": la.Matches})
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"customer": saved, "phoneDisplay": optical.PhoneDisplay(saved.Phone)})
}

type rxView struct {
	optical.Rx
	ReadBack     []string `json:"readBack"`
	SupersededBy string   `json:"supersededBy,omitempty"`
	Jobs         []string `json:"jobs"`
}

type jobSummary struct {
	ID          string             `json:"id"`
	CustomerID  string             `json:"customerId"`
	Customer    string             `json:"customer"`
	RxID        string             `json:"rxId"`
	Design      string             `json:"design"`
	Lab         string             `json:"lab"`
	OrderedOn   string             `json:"orderedOn"`
	Status      string             `json:"status"`
	StatusLabel string             `json:"statusLabel"`
	StatusOn    string             `json:"statusOn"`
	RemakeOf    string             `json:"remakeOf,omitempty"`
	Warnings    []string           `json:"warnings"`
	Warranty    []optical.Warranty `json:"warranty"`
	MessageSent bool               `json:"messageSent"`
}

func summarise(b *optical.Book, j optical.Job, today string) jobSummary {
	st := optical.Replay(j)
	c, _ := b.Customer(j.CustomerID)
	return jobSummary{
		ID: j.ID, CustomerID: j.CustomerID, Customer: c.Name, RxID: j.Rx.ID,
		Design: optionLabel(optical.Designs, j.Lens.Design), Lab: j.Lab, OrderedOn: j.OrderedOn,
		Status: st.Status, StatusLabel: st.StatusLabel, StatusOn: st.StatusOn, RemakeOf: j.RemakeOf,
		Warnings:    append(st.Warnings, b.Flags(j)...),
		Warranty:    []optical.Warranty{optical.WarrantyOn("lens", j.LensWarrantyMonths, st.CollectedOn, today), optical.WarrantyOn("frame", j.FrameWarrantyMonths, st.CollectedOn, today)},
		MessageSent: st.MessageSent != nil,
	}
}

func optionLabel(list []optical.Option, v string) string {
	for _, o := range list {
		if o.Value == v {
			return o.Label
		}
	}
	return v
}

func (s *Server) handleCustomer(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	today := s.today()
	var out map[string]any
	s.store.Read(func(b *optical.Book) {
		c, ok := b.Customer(id)
		if !ok {
			return
		}
		rxs := []rxView{}
		for _, rx := range b.CustomerRxs(id) {
			v := rxView{Rx: rx, Jobs: []string{}, ReadBack: []string{
				"Right eye (R / OD): " + rx.Right.ReadBack(), "Left eye (L / OS): " + rx.Left.ReadBack(), "PD: " + rx.PD.Text(),
			}}
			if by, done := b.SupersededBy(rx.ID); done {
				v.SupersededBy = by.ID
			}
			for _, j := range b.Jobs {
				if j.Rx.ID == rx.ID {
					v.Jobs = append(v.Jobs, j.ID)
				}
			}
			rxs = append(rxs, v)
		}
		jobs := []jobSummary{}
		for i := len(b.Jobs) - 1; i >= 0; i-- {
			if b.Jobs[i].CustomerID == id {
				jobs = append(jobs, summarise(b, b.Jobs[i], today))
			}
		}
		out = map[string]any{"customer": row(b, c), "lookAlikes": b.LookAlikes(c.ID, c.Name, c.Phone), "prescriptions": rxs, "jobs": jobs, "today": today}
	})
	if out == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no customer %q", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- prescriptions ----------

type rxRequest struct {
	CustomerID string          `json:"customerId"`
	Supersedes string          `json:"supersedes"`
	Reason     string          `json:"reason"`
	Rx         optical.RxInput `json:"rx"`
}

func (s *Server) handleRxCheck(w http.ResponseWriter, r *http.Request) {
	var in rxRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var plan optical.RxPlan
	s.store.Read(func(b *optical.Book) { plan = b.PlanRx(in.CustomerID, in.Supersedes, in.Reason, in.Rx, s.today()) })
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleAddRx(w http.ResponseWriter, r *http.Request) {
	var in rxRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var plan optical.RxPlan
	err := s.store.Write(func(b *optical.Book) error {
		var err error
		plan, err = b.AddRx(in.CustomerID, in.Supersedes, in.Reason, in.Rx, s.today(), s.now())
		return err
	})
	if writeValidation(w, err, plan) {
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// ---------- jobs ----------

type jobView struct {
	jobSummary
	Job          optical.Job       `json:"job"`
	Order        []string          `json:"order"`
	Voided       []int             `json:"voided"`
	Remakes      []string          `json:"remakes"`
	Message      string            `json:"message,omitempty"`
	MessageError string            `json:"messageError,omitempty"`
	SMSLink      string            `json:"smsLink,omitempty"`
	WhatsApp     string            `json:"whatsAppLink,omitempty"`
	Phone        string            `json:"phone"`
	SentEvent    *optical.Event    `json:"sentEvent,omitempty"`
	Original     *jobSummary       `json:"original,omitempty"`
	Problems     []optical.Problem `json:"problems,omitempty"`
	LastStep     int               `json:"lastStep"`
}

func view(b *optical.Book, j optical.Job, today string) jobView {
	st := optical.Replay(j)
	v := jobView{jobSummary: summarise(b, j, today), Job: j, Order: optical.LabOrder(j, b.Settings), Voided: st.Voided, Remakes: b.Remakes(j.ID), SentEvent: st.MessageSent, LastStep: st.LastStep}
	c, _ := b.Customer(j.CustomerID)
	v.Phone = optical.PhoneDisplay(c.Phone)
	if st.Status == optical.Ready {
		msg, err := optical.ReadyMessage(c.Name, j.ID, b.Settings.ShopName, b.Settings.ShopPhone)
		if err != nil {
			v.MessageError = err.Error()
		} else {
			v.Message, v.SMSLink, v.WhatsApp = msg, optical.SMSLink(c.Phone, msg), optical.WhatsAppLink(c.Phone, msg)
		}
	}
	if j.RemakeOf != "" {
		if i := b.JobIndex(j.RemakeOf); i >= 0 {
			o := summarise(b, b.Jobs[i], j.OrderedOn) // the original's warranty on the day the remake was opened
			v.Original = &o
		}
	}
	return v
}

func (s *Server) handleJobCheck(w http.ResponseWriter, r *http.Request) {
	var in optical.OrderInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out jobView
	s.store.Read(func(b *optical.Book) {
		j, problems := b.PlanJob(in, s.today(), s.now())
		if problems == nil {
			problems = []optical.Problem{}
		}
		out.Problems = problems
		if len(problems) == 0 {
			j.ID = "(number given on saving)"
			out.Order = optical.LabOrder(j, b.Settings)
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"problems": out.Problems, "order": out.Order})
}

func (s *Server) handleAddJob(w http.ResponseWriter, r *http.Request) {
	var in optical.OrderInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var j optical.Job
	err := s.store.Write(func(b *optical.Book) error {
		var err error
		j, err = b.AddJob(in, s.today(), s.now())
		return err
	})
	if writeValidation(w, err, nil) {
		return
	}
	var out jobView
	s.store.Read(func(b *optical.Book) { out = view(b, j, s.today()) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("status")
	if filter != "" && filter != "open" && optionLabel(optical.Statuses, filter) == filter {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a status", filter))
		return
	}
	today := s.today()
	out := []jobSummary{}
	s.store.Read(func(b *optical.Book) {
		for i := len(b.Jobs) - 1; i >= 0; i-- {
			sm := summarise(b, b.Jobs[i], today)
			closed := sm.Status == optical.Collected || sm.Status == optical.Cancelled
			if filter == "" || (filter == "open" && !closed) || sm.Status == filter {
				out = append(out, sm)
			}
		}
	})
	// Ready jobs first: they are the ones a customer is waiting to hear about.
	order := map[string]int{optical.Ready: 0, optical.Fitted: 1, optical.AtLab: 2, optical.Ordered: 3, optical.Collected: 4, optical.Cancelled: 5}
	sort.SliceStable(out, func(a, b int) bool { return order[out[a].Status] < order[out[b].Status] })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleJob(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	var out *jobView
	s.store.Read(func(b *optical.Book) {
		if i := b.JobIndex(id); i >= 0 {
			v := view(b, b.Jobs[i], s.today())
			out = &v
		}
	})
	if out == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no job %q", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type eventRequest struct {
	JobID string `json:"jobId"`
	optical.EventInput
}

func (s *Server) handleEvent(w http.ResponseWriter, r *http.Request) {
	var in eventRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err := s.store.Write(func(b *optical.Book) error {
		i := b.JobIndex(in.JobID)
		if i < 0 {
			return fmt.Errorf("no job %q", in.JobID)
		}
		_, err := optical.Append(&b.Jobs[i], in.EventInput, s.today(), s.now())
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out jobView
	s.store.Read(func(b *optical.Book) { out = view(b, b.Jobs[b.JobIndex(in.JobID)], s.today()) })
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

// writeValidation answers a refused save. It reports true when it wrote.
func writeValidation(w http.ResponseWriter, err error, extra any) bool {
	if err == nil {
		return false
	}
	var v *optical.ValidationError
	if errors.As(err, &v) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "problems": v.Problems, "plan": extra})
		return true
	}
	writeError(w, http.StatusInternalServerError, err)
	return true
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

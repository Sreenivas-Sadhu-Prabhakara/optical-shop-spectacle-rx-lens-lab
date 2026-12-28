package optical

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// Settings are the shop's own details.
type Settings struct {
	ShopName  string `json:"shopName"`
	ShopPhone string `json:"shopPhone"`
	Country   string `json:"country"` // IN or PH: how a local mobile number is read
}

// Customer is a person the shop makes glasses for. Contact details can be
// corrected; prescriptions and jobs cannot.
type Customer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Phone     string `json:"phone"` // international digits, no plus
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// Counters number new records. They only ever go up, so an ID is never reused.
type Counters struct {
	Customer int `json:"customer"`
	Rx       int `json:"rx"`
	Job      int `json:"job"`
}

// Book is everything the shop keeps: one JSON file.
type Book struct {
	Settings      Settings   `json:"settings"`
	Customers     []Customer `json:"customers"`
	Prescriptions []Rx       `json:"prescriptions"`
	Jobs          []Job      `json:"jobs"`
	Next          Counters   `json:"next"`
}

// New is an empty book.
func New() *Book {
	b := &Book{}
	b.Normalise()
	return b
}

// Normalise fills nil lists so the JSON always has arrays.
func (b *Book) Normalise() {
	if b.Customers == nil {
		b.Customers = []Customer{}
	}
	if b.Prescriptions == nil {
		b.Prescriptions = []Rx{}
	}
	if b.Jobs == nil {
		b.Jobs = []Job{}
	}
	for i := range b.Jobs {
		if b.Jobs[i].Events == nil {
			b.Jobs[i].Events = []Event{}
		}
	}
}

// ValidationError carries the problems that stop something being saved.
type ValidationError struct{ Problems []Problem }

func (v *ValidationError) Error() string {
	var msgs []string
	for _, p := range v.Problems {
		msgs = append(msgs, p.Message)
	}
	return strings.Join(msgs, "; ")
}

// NameKey is a name with case, spaces and punctuation removed: "A. Rao" and
// "a rao" are the same key.
func NameKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// initialKey is the first initial and the last word of a name: "A. Rao" and
// "Asha Rao" both give "a rao".
func initialKey(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) < 2 {
		return ""
	}
	return string([]rune(words[0])[0]) + " " + words[len(words)-1]
}

// LookAlike is another customer who may be the same person, and why.
type LookAlike struct {
	Customer Customer `json:"customer"`
	Why      string   `json:"why"`
}

// LookAlikes are the customers who may be the same person as name/phone,
// other than the one with id self.
func (b *Book) LookAlikes(self, name, phone string) []LookAlike {
	out := []LookAlike{}
	key, ini := NameKey(name), initialKey(name)
	for _, c := range b.Customers {
		if c.ID == self {
			continue
		}
		var why []string
		if phone != "" && c.Phone == phone {
			why = append(why, "same mobile number")
		}
		if key != "" && NameKey(c.Name) == key {
			why = append(why, "same name once spaces and punctuation are ignored")
		} else if ini != "" && initialKey(c.Name) == ini {
			why = append(why, "same first initial and last name")
		}
		if len(why) > 0 {
			out = append(out, LookAlike{Customer: c, Why: strings.Join(why, ", ")})
		}
	}
	return out
}

// ErrLookAlike is returned when a new customer looks like an existing one
// and the person has not said they are different.
type ErrLookAlike struct{ Matches []LookAlike }

func (e *ErrLookAlike) Error() string {
	var names []string
	for _, m := range e.Matches {
		names = append(names, fmt.Sprintf("%s %s (%s)", m.Customer.ID, m.Customer.Name, m.Why))
	}
	return "this may be a customer you already have: " + strings.Join(names, "; ") + ". Open that record, or confirm this is a different person"
}

// AddCustomer adds a customer. A look-alike stops it unless confirmed: two
// records for one person split their prescriptions in two.
func (b *Book) AddCustomer(name, phone string, confirmDifferent bool, now string) (Customer, error) {
	c, err := b.checkCustomer("", name, phone)
	if err != nil {
		return Customer{}, err
	}
	if m := b.LookAlikes("", c.Name, c.Phone); len(m) > 0 && !confirmDifferent {
		return Customer{}, &ErrLookAlike{Matches: m}
	}
	b.Next.Customer++
	c.ID = fmt.Sprintf("C-%04d", b.Next.Customer)
	c.CreatedAt = now
	b.Customers = append(b.Customers, c)
	return c, nil
}

// UpdateCustomer corrects a customer's name or number.
func (b *Book) UpdateCustomer(id, name, phone string, confirmDifferent bool, now string) (Customer, error) {
	i := b.customerIndex(id)
	if i < 0 {
		return Customer{}, fmt.Errorf("no customer %s", id)
	}
	c, err := b.checkCustomer(id, name, phone)
	if err != nil {
		return Customer{}, err
	}
	if m := b.LookAlikes(id, c.Name, c.Phone); len(m) > 0 && !confirmDifferent {
		return Customer{}, &ErrLookAlike{Matches: m}
	}
	b.Customers[i].Name, b.Customers[i].Phone, b.Customers[i].UpdatedAt = c.Name, c.Phone, now
	return b.Customers[i], nil
}

func (b *Book) checkCustomer(id, name, phone string) (Customer, error) {
	c := Customer{ID: id, Name: strings.Join(strings.Fields(name), " ")}
	if c.Name == "" {
		return c, errors.New("the customer's name is needed")
	}
	p, err := NormalisePhone(phone, b.Settings.Country)
	if err != nil {
		return c, err
	}
	c.Phone = p
	return c, nil
}

func (b *Book) customerIndex(id string) int {
	for i, c := range b.Customers {
		if c.ID == id {
			return i
		}
	}
	return -1
}

// Customer finds a customer by ID.
func (b *Book) Customer(id string) (Customer, bool) {
	if i := b.customerIndex(id); i >= 0 {
		return b.Customers[i], true
	}
	return Customer{}, false
}

// Search finds customers whose name (ignoring case, spaces and punctuation)
// or number contains q. An empty q lists everyone, newest first.
func (b *Book) Search(q string) []Customer {
	key := NameKey(q)
	var digitsOnly strings.Builder
	for _, r := range q {
		if r >= '0' && r <= '9' {
			digitsOnly.WriteRune(r)
		}
	}
	d := strings.TrimLeft(digitsOnly.String(), "0")
	out := []Customer{}
	for i := len(b.Customers) - 1; i >= 0; i-- {
		c := b.Customers[i]
		if key == "" || strings.Contains(NameKey(c.Name), key) || (len(d) >= 4 && strings.Contains(c.Phone, d)) || strings.EqualFold(c.ID, strings.TrimSpace(q)) {
			out = append(out, c)
		}
	}
	return out
}

// Rx finds a prescription by ID.
func (b *Book) Rx(id string) (Rx, bool) {
	for _, r := range b.Prescriptions {
		if r.ID == id {
			return r, true
		}
	}
	return Rx{}, false
}

// SupersededBy is the prescription that corrects id, if any.
func (b *Book) SupersededBy(id string) (Rx, bool) {
	for _, r := range b.Prescriptions {
		if r.Supersedes == id {
			return r, true
		}
	}
	return Rx{}, false
}

// CustomerRxs are a customer's prescriptions, newest exam first.
func (b *Book) CustomerRxs(customerID string) []Rx {
	out := []Rx{}
	for _, r := range b.Prescriptions {
		if r.CustomerID == customerID {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ExamDate != out[j].ExamDate {
			return out[i].ExamDate > out[j].ExamDate
		}
		if out[i].RecordedAt != out[j].RecordedAt {
			return out[i].RecordedAt > out[j].RecordedAt
		}
		return out[i].ID > out[j].ID // same exam, same second: the later record (a correction) first
	})
	return out
}

// RxPlan is what saving a prescription would do, shown before it is saved.
type RxPlan struct {
	Rx       Rx        `json:"rx"`
	ReadBack []string  `json:"readBack"`
	Problems []Problem `json:"problems"`
	Warnings []Problem `json:"warnings"`
	// Jobs already ordered on the prescription being corrected. They keep the
	// old figures: the person is told which before saving.
	AffectedJobs []string `json:"affectedJobs"`
}

// PlanRx checks a prescription without saving it.
func (b *Book) PlanRx(customerID, supersedes, reason string, in RxInput, today string) RxPlan {
	rx, problems, warnings := ParseRx(in, today)
	plan := RxPlan{Problems: problems, Warnings: warnings, AffectedJobs: []string{}}
	if problems == nil {
		plan.Problems = []Problem{}
	}
	if warnings == nil {
		plan.Warnings = []Problem{}
	}
	if _, ok := b.Customer(customerID); !ok {
		plan.Problems = append(plan.Problems, Problem{"customerId", fmt.Sprintf("no customer %q", customerID)})
	}
	rx.CustomerID = customerID
	if supersedes = strings.TrimSpace(supersedes); supersedes != "" {
		old, ok := b.Rx(supersedes)
		switch {
		case !ok:
			plan.Problems = append(plan.Problems, Problem{"supersedes", fmt.Sprintf("no prescription %q to correct", supersedes)})
		case old.CustomerID != customerID:
			plan.Problems = append(plan.Problems, Problem{"supersedes", fmt.Sprintf("%s belongs to another customer", supersedes)})
		default:
			if by, done := b.SupersededBy(supersedes); done {
				plan.Problems = append(plan.Problems, Problem{"supersedes", fmt.Sprintf("%s was already corrected by %s: correct that one instead", supersedes, by.ID)})
			}
			if strings.TrimSpace(reason) == "" {
				plan.Problems = append(plan.Problems, Problem{"reason", "say why the prescription is being corrected"})
			}
			for _, j := range b.Jobs {
				if j.Rx.ID == supersedes {
					plan.AffectedJobs = append(plan.AffectedJobs, j.ID)
				}
			}
		}
		rx.Supersedes, rx.Reason = supersedes, strings.TrimSpace(reason)
	}
	plan.Rx = rx
	plan.ReadBack = []string{
		"Right eye (R / OD): " + rx.Right.ReadBack(),
		"Left eye (L / OS): " + rx.Left.ReadBack(),
		"PD: " + rx.PD.Text(),
	}
	return plan
}

// AddRx saves a prescription that PlanRx accepts.
func (b *Book) AddRx(customerID, supersedes, reason string, in RxInput, today, now string) (RxPlan, error) {
	plan := b.PlanRx(customerID, supersedes, reason, in, today)
	if len(plan.Problems) > 0 {
		return plan, &ValidationError{Problems: plan.Problems}
	}
	b.Next.Rx++
	plan.Rx.ID = fmt.Sprintf("RX-%04d", b.Next.Rx)
	plan.Rx.RecordedAt = now
	b.Prescriptions = append(b.Prescriptions, plan.Rx)
	return plan, nil
}

// JobIndex finds a job by ID.
func (b *Book) JobIndex(id string) int {
	for i, j := range b.Jobs {
		if j.ID == id {
			return i
		}
	}
	return -1
}

// PlanJob checks an order without saving it and returns the job it would make.
func (b *Book) PlanJob(in OrderInput, today, now string) (Job, []Problem) {
	var problems []Problem
	c, ok := b.Customer(strings.TrimSpace(in.CustomerID))
	if !ok {
		return Job{}, []Problem{{"customerId", "choose the customer first"}}
	}
	rx, ok := b.Rx(strings.TrimSpace(in.RxID))
	if !ok || rx.CustomerID != c.ID {
		return Job{}, []Problem{{"rxId", "choose one of this customer's prescriptions"}}
	}
	if by, corrected := b.SupersededBy(rx.ID); corrected {
		return Job{}, []Problem{{"rxId", fmt.Sprintf("%s was corrected by %s (%s): order on %s", rx.ID, by.ID, by.Reason, by.ID)}}
	}
	lens, frame, lm, fm, problems := CheckOrder(in, rx)
	j := Job{
		CustomerID: c.ID, Rx: rx, Lens: lens, Frame: frame, Lab: strings.TrimSpace(in.Lab),
		LensWarrantyMonths: lm, FrameWarrantyMonths: fm,
		RemakeReason: strings.TrimSpace(in.RemakeReason), Notes: strings.TrimSpace(in.Notes),
		OrderedOn: today, CreatedAt: now, Events: []Event{},
	}
	if r := strings.TrimSpace(in.RemakeOf); r != "" {
		i := b.JobIndex(r)
		switch {
		case i < 0:
			problems = append(problems, Problem{"remakeOf", fmt.Sprintf("no job %q to remake", r)})
		case b.Jobs[i].CustomerID != c.ID:
			problems = append(problems, Problem{"remakeOf", fmt.Sprintf("%s is another customer's job", r)})
		default:
			j.RemakeOf = r
		}
	}
	return j, problems
}

// AddJob saves an order and opens its log at "ordered".
func (b *Book) AddJob(in OrderInput, today, now string) (Job, error) {
	j, problems := b.PlanJob(in, today, now)
	if len(problems) > 0 {
		return Job{}, &ValidationError{Problems: problems}
	}
	b.Next.Job++
	j.ID = fmt.Sprintf("J-%04d", b.Next.Job)
	j.Events = []Event{{Seq: 1, Kind: KindStatus, Status: Ordered, On: today, At: now}}
	b.Jobs = append(b.Jobs, j)
	return j, nil
}

// Remakes are the jobs opened as remakes of id.
func (b *Book) Remakes(id string) []string {
	out := []string{}
	for _, j := range b.Jobs {
		if j.RemakeOf == id {
			out = append(out, j.ID)
		}
	}
	return out
}

// Flags are the warnings about a job that depend on the rest of the book.
func (b *Book) Flags(j Job) []string {
	out := []string{}
	if by, ok := b.SupersededBy(j.Rx.ID); ok {
		out = append(out, fmt.Sprintf("Ordered on %s, which was later corrected by %s (%s). This job still carries the old figures: check the lenses, and open a remake if they are wrong.", j.Rx.ID, by.ID, by.Reason))
	}
	return out
}

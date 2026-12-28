package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

type harness struct {
	t     *testing.T
	path  string
	srv   *Server
	clock time.Time
}

func newHarness(t *testing.T) *harness {
	h := &harness{t: t, path: filepath.Join(t.TempDir(), "book-data.json"), clock: time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local)}
	h.restart()
	return h
}

func (h *harness) restart() {
	store, err := OpenStore(h.path)
	if err != nil {
		h.t.Fatal(err)
	}
	h.srv = NewServer(store, fstest.MapFS{"index.html": {Data: []byte("ok")}}, func() time.Time { return h.clock })
}

func (h *harness) do(method, path string, body any) (int, map[string]any) {
	h.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if s, ok := body.(string); ok {
			buf.WriteString(s)
		} else {
			_ = json.NewEncoder(&buf).Encode(body)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out == nil {
		var list []any
		if json.Unmarshal(rec.Body.Bytes(), &list) == nil {
			out = map[string]any{"list": list}
		}
	}
	return rec.Code, out
}

func (h *harness) ok(method, path string, body any) map[string]any {
	h.t.Helper()
	code, out := h.do(method, path, body)
	if code != http.StatusOK {
		h.t.Fatalf("%s %s: %d %v", method, path, code, out)
	}
	return out
}

func rxBody(customer string) map[string]any {
	return map[string]any{"customerId": customer, "rx": map[string]any{
		"examDate":    "2026-12-20",
		"right":       map[string]string{"sph": "-2.25", "cyl": "-0.75", "axis": "90", "add": "+2.00"},
		"left":        map[string]string{"sph": "-2.00", "cyl": "-0.50", "axis": "180", "add": "+2.00"},
		"pdBinocular": "64", "pdNear": "61",
	}}
}

func orderBody(customer, rx string) map[string]any {
	return map[string]any{"customerId": customer, "rxId": rx, "eyes": "both", "design": "progressive", "index": "1.60",
		"coatings": []string{"anti-reflective"}, "tintType": "none", "fitHeightR": "20", "fitHeightL": "20",
		"frameDescription": "Acme 1", "lab": "City Lab", "lensWarrantyMonths": "12", "frameWarrantyMonths": "6"}
}

func setup(h *harness) (customer, rx, job string) {
	h.ok("PUT", "/api/settings", map[string]string{"shopName": "Clear View", "country": "IN"})
	c := h.ok("POST", "/api/customers", map[string]any{"name": "Asha Rao", "phone": "98765 43210"})
	customer = c["customer"].(map[string]any)["id"].(string)
	r := h.ok("POST", "/api/rx", rxBody(customer))
	rx = r["rx"].(map[string]any)["id"].(string)
	j := h.ok("POST", "/api/jobs", orderBody(customer, rx))
	job = j["job"].(map[string]any)["id"].(string)
	return
}

func TestFullJobSurvivesRestart(t *testing.T) {
	h := newHarness(t)
	_, _, job := setup(h)
	for _, s := range []map[string]any{
		{"jobId": job, "kind": "status", "status": "at-lab"},
		{"jobId": job, "kind": "status", "status": "ready", "checked": true},
	} {
		h.ok("POST", "/api/job/event", s)
	}
	v := h.ok("GET", "/api/job?id="+job, nil)
	if !strings.HasPrefix(v["smsLink"].(string), "sms:+919876543210?body=Hello%20Asha") || !strings.HasPrefix(v["whatsAppLink"].(string), "https://wa.me/919876543210?text=") {
		t.Fatalf("links %v %v", v["smsLink"], v["whatsAppLink"])
	}
	if v["messageSent"].(bool) {
		t.Fatal("a prepared message shows as sent")
	}
	h.ok("POST", "/api/job/event", map[string]any{"jobId": job, "kind": "message", "channel": "sms"})
	if code, _ := h.do("POST", "/api/job/event", map[string]any{"jobId": job, "kind": "status", "status": "collected", "on": "2026-12-27"}); code != 400 {
		t.Fatal("collected dated before the job was ready")
	}
	h.clock = h.clock.Add(48 * time.Hour)
	h.ok("POST", "/api/job/event", map[string]any{"jobId": job, "kind": "status", "status": "collected", "on": "2026-12-29"})
	h.restart()
	v = h.ok("GET", "/api/job?id="+job, nil)
	if v["status"] != "collected" || !v["messageSent"].(bool) {
		t.Fatalf("after restart %v", v["status"])
	}
	w := v["warranty"].([]any)[0].(map[string]any)
	if w["through"] != "2027-12-28" || w["state"] != "covered" {
		t.Fatalf("warranty %v", w)
	}
	if _, ok := v["smsLink"]; ok {
		t.Fatal("message still offered after collection")
	}
	info, err := os.Stat(h.path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v %v", info.Mode().Perm(), err)
	}
}

func TestLookAlikeIs409(t *testing.T) {
	h := newHarness(t)
	setup(h)
	code, out := h.do("POST", "/api/customers", map[string]any{"name": "A. Rao", "phone": "90000 00000"})
	if code != http.StatusConflict || len(out["lookAlikes"].([]any)) != 1 {
		t.Fatalf("%d %v", code, out)
	}
	h.ok("POST", "/api/customers", map[string]any{"name": "A. Rao", "phone": "90000 00000", "confirmDifferent": true})
}

func TestRejectsBadInput(t *testing.T) {
	h := newHarness(t)
	customer, rx, job := setup(h)
	for name, c := range map[string]struct {
		method, path string
		body         any
	}{
		"unknown field":    {"POST", "/api/job/event", map[string]any{"jobId": job, "kind": "status", "status": "at-lab", "sneaky": 1}},
		"placeholder":      {"POST", "/api/job/event", map[string]any{"jobId": job, "kind": "status", "status": "Choose the new status"}},
		"no job":           {"POST", "/api/job/event", map[string]any{"jobId": "J-9999", "kind": "status", "status": "at-lab"}},
		"bad json":         {"POST", "/api/jobs", "{"},
		"bad status query": {"GET", "/api/jobs?status=done", nil},
		"no country":       {"PUT", "/api/settings", map[string]string{"shopName": "x", "country": "US"}},
		"unsigned rx": {"POST", "/api/rx", map[string]any{"customerId": customer, "rx": map[string]any{"examDate": "2026-12-20",
			"right": map[string]string{"sph": "2.25"}, "left": map[string]string{"sph": "-2.00"}, "pdBinocular": "64"}}},
		"order no lab": {"POST", "/api/jobs", func() map[string]any { o := orderBody(customer, rx); o["lab"] = ""; return o }()},
	} {
		if code, out := h.do(c.method, c.path, c.body); code < 400 {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	code, out := h.do("POST", "/api/rx", map[string]any{"customerId": customer, "rx": map[string]any{"examDate": "2026-12-20",
		"right": map[string]string{"sph": "2.25"}, "left": map[string]string{"sph": "-2.00"}, "pdBinocular": "64"}})
	if code != 400 || out["problems"] == nil {
		t.Fatalf("rx refusal carries no problems list: %v", out)
	}
}

func TestCorrectionFlagsJobAndBlocksOldRx(t *testing.T) {
	h := newHarness(t)
	customer, rx, job := setup(h)
	fix := rxBody(customer)
	fix["supersedes"], fix["reason"] = rx, "axis misread"
	fix["rx"].(map[string]any)["right"].(map[string]string)["axis"] = "85"
	plan := h.ok("POST", "/api/rx/check", fix)
	if a := plan["affectedJobs"].([]any); len(a) != 1 || a[0] != job {
		t.Fatalf("affected %v", plan["affectedJobs"])
	}
	h.ok("POST", "/api/rx", fix)
	v := h.ok("GET", "/api/job?id="+job, nil)
	if w := v["warnings"].([]any); len(w) != 1 || !strings.Contains(w[0].(string), "later corrected") {
		t.Fatalf("warnings %v", v["warnings"])
	}
	if code, _ := h.do("POST", "/api/jobs", orderBody(customer, rx)); code != 400 {
		t.Fatal("ordered on a corrected Rx")
	}
	c := h.ok("GET", "/api/customer?id="+customer, nil)
	rxs := c["prescriptions"].([]any)
	if len(rxs) != 2 || rxs[1].(map[string]any)["supersededBy"] != "RX-0002" || rxs[0].(map[string]any)["id"] != "RX-0002" {
		t.Fatalf("%v", rxs)
	}
}

func TestOrderPreviewMatchesSaved(t *testing.T) {
	h := newHarness(t)
	customer, rx, _ := setup(h)
	prev := h.ok("POST", "/api/jobs/check", orderBody(customer, rx))
	saved := h.ok("POST", "/api/jobs", orderBody(customer, rx))
	p, s := prev["order"].([]any), saved["order"].([]any)
	if len(p) != len(s) || len(p) < 10 {
		t.Fatalf("preview %d lines, saved %d", len(p), len(s))
	}
	for i := 1; i < len(p); i++ { // line 0 carries the job number
		if p[i] != s[i] {
			t.Errorf("line %d: preview %q saved %q", i, p[i], s[i])
		}
	}
}

func TestTodayIsTakenPerRequest(t *testing.T) {
	h := newHarness(t)
	_, _, job := setup(h)
	h.clock = h.clock.Add(24 * time.Hour)
	v := h.ok("POST", "/api/job/event", map[string]any{"jobId": job, "kind": "status", "status": "at-lab"})
	events := v["job"].(map[string]any)["events"].([]any)
	if events[1].(map[string]any)["on"] != "2026-12-29" {
		t.Fatalf("event dated %v", events[1])
	}
}

func TestStaticServed(t *testing.T) {
	h := newHarness(t)
	if code, _ := h.do("GET", "/", nil); code != 200 {
		t.Fatal(code)
	}
	var _ fs.FS = fstest.MapFS{}
}

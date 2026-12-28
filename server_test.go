package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestServer(t *testing.T, day string) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	s := NewServer(store, ui)
	now, _ := time.Parse("2006-01-02 15:04", day+" 11:00")
	s.now = func() time.Time { return now }
	return s, path
}

func do(t *testing.T, s *Server, method, path, body string) (int, map[string]any, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	raw, _ := io.ReadAll(rec.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return rec.Code, out, string(raw)
}

const orderBody = `{"kind":"order","order":{"number":"PO-7","date":"2026-01-10",
 "exporter":{"name":"Made-up Exports","gstin":"27AAPFU0939F1ZV","address":"Pune"},
 "council":"EEPC India","rcmc":"R-1","rcmcValidTo":"2030-01-01",
 "supplier":{"name":"Made-up Castings","gstin":"24AAACC1206D1ZM","address":"Rajkot"},
 "officer":"Superintendent, Range II","supply":"inter","route":"direct","exportFrom":"INNSA1",
 "lines":[{"description":"Valves","hsn":"848180","unit":"pcs","qty":"100","value":"1,00,000"}]}}`

func TestServerRoundTrip(t *testing.T) {
	s, path := newTestServer(t, "2026-01-20")

	code, st, _ := do(t, s, "GET", "/api/state", "")
	if code != 200 || st["today"] != "2026-01-20" {
		t.Fatalf("state %d %v", code, st["today"])
	}
	if code, _, _ := do(t, s, "POST", "/api/record", orderBody); code != 200 {
		t.Fatalf("order %d", code)
	}
	// A decimal comma in the invoice value is refused and the message quotes it.
	code, out, _ := do(t, s, "POST", "/api/record", `{"kind":"invoice","invoice":{"order":1,"number":"A-1","date":"2026-01-15","lines":[{"line":0,"qty":"100","value":"1000,50"}]}}`)
	if code != 400 || !strings.Contains(out["error"].(string), "1000,50") {
		t.Fatalf("decimal comma: %d %v", code, out)
	}
	if code, out, _ := do(t, s, "POST", "/api/record", `{"kind":"invoice","invoice":{"order":1,"number":"A-1","date":"2026-01-15","lines":[{"line":0,"qty":"100","value":"1,00,000"}]}}`); code != 200 {
		t.Fatalf("invoice %d %v", code, out)
	}
	// Unknown fields are refused rather than ignored.
	if code, _, _ := do(t, s, "POST", "/api/record", `{"kind":"invoice","bogus":1}`); code != 400 {
		t.Fatalf("unknown field accepted: %d", code)
	}

	_, st, _ = do(t, s, "GET", "/api/state?asOf=2026-04-01", "")
	board := st["board"].(map[string]any)
	inv := board["invoices"].([]any)[0].(map[string]any)
	if inv["deadline"] != "2026-04-15" || inv["level"] != "amber" {
		t.Fatalf("board %v %v", inv["deadline"], inv["level"])
	}

	// Letters render, carry the layout notice, and say the copy is not yet sent.
	code, _, page := do(t, s, "GET", "/letter?doc=intimation&ref=1", "")
	if code != 200 || !strings.Contains(page, "own working layout") || !strings.Contains(page, "Not marked sent to the officer") {
		t.Fatalf("intimation letter %d", code)
	}
	if code, _, _ := do(t, s, "GET", "/letter?doc=proof&ref=1", ""); code != 404 {
		t.Fatalf("proof of an order: %d", code)
	}

	// Restart: the data is still there and the chain verifies.
	store2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	s2 := NewServer(store2, ui)
	_, st, _ = do(t, s2, "GET", "/api/state", "")
	if v := st["verify"].(map[string]any); v["ok"] != true || v["entries"].(float64) != 2 {
		t.Fatalf("after restart %v", v)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v", info.Mode().Perm())
	}
}

func TestSettingsValidation(t *testing.T) {
	s, _ := newTestServer(t, "2026-01-20")
	if code, _, _ := do(t, s, "PUT", "/api/settings", `{"exporter":{"name":"X","gstin":"27AAPFU0939F1ZW","address":""},"council":"","rcmc":"","rcmcValidTo":"","warnDays":"15"}`); code != 400 {
		t.Fatalf("bad GSTIN saved: %d", code)
	}
	if code, _, _ := do(t, s, "PUT", "/api/settings", `{"exporter":{"name":"X","gstin":"","address":""},"council":"","rcmc":"","rcmcValidTo":"","warnDays":"90"}`); code != 400 {
		t.Fatalf("warning window of 90 saved: %d", code)
	}
	do(t, s, "POST", "/api/record", orderBody)
	code, out, _ := do(t, s, "PUT", "/api/settings", `{"exporter":{"name":"Made-up Exports","gstin":"27AAPFU0939F1ZV","address":"Pune"},"council":"EEPC India","rcmc":"R-2","rcmcValidTo":"2030-01-01","warnDays":"20"}`)
	if code != 200 || len(out["stale"].([]any)) != 1 {
		t.Fatalf("a changed RCMC should name the order still carrying the old one: %d %v", code, out["stale"])
	}
}

func TestStaticAssetsServed(t *testing.T) {
	s, _ := newTestServer(t, "2026-01-20")
	for _, p := range []string{"/", "/assets/app.js", "/assets/app.css", "/assets/print.js", "/assets/style.css"} {
		if code, _, _ := do(t, s, "GET", p, ""); code != 200 {
			t.Errorf("%s: %d", p, code)
		}
	}
}

package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"vendrix/backend/internal/httpx"
)

// TestAdminCredentialIntegration (7.7, 11.8 item 9, 12.2): shudhu owner; PUT 204 ar upsert, GET e shudhu provider
// ar updated_at; ochena provider 404 (DB CHECK er age), 64 KB er beshi 413, object na ba khali 400; audit
// credential.set {provider} ar alert.security {provider, staff_id} ek tx e; secret log, audit, job, response ba
// DB te plain na.
func TestAdminCredentialIntegration(t *testing.T) {
	f := newAdminFx(t)
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	mux := http.NewServeMux()
	NewHandlers(f.d, log, previewSecret, testKey).AdminRoutes(mux, func(h http.Handler) http.Handler { return h })
	f.srv = httpx.Chain(httpx.JSONErrors(mux), httpx.RequestID, httpx.Log(log, mux), httpx.Recover(log))
	const base = "/api/admin/credentials"
	const marker = "marker-s3cr3t"
	secret := func(v string) string { return `{"api_key":"` + marker + v + `"}` }
	var bodies strings.Builder // shob response

	type item map[string]any
	list := func() []item {
		t.Helper()
		r := httptest.NewRequest("GET", base, nil)
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, r.WithContext(httpx.WithStaff(r.Context(), f.a)))
		var res struct {
			Items []item `json:"items"`
		}
		bodies.Write(w.Body.Bytes())
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Items == nil {
			t.Fatalf("list: %d %s", w.Code, w.Body.String())
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("Cache-Control: %q", cc)
		}
		return res.Items
	}
	updatedAt := func(it item) time.Time {
		t.Helper()
		s, _ := it["updated_at"].(string)
		at, err := time.Parse(time.RFC3339Nano, s)
		if err != nil || len(it) != 2 {
			t.Fatalf("item e shudhu provider ar updated_at: %v", it)
		}
		return at
	}
	if got := list(); len(got) != 0 {
		t.Errorf("shuru: %v", got)
	}

	// set, abar set: ek row, notun secret, protibar audit ar alert (dedupe na)
	f.noContent(f.a, "PUT", base+"/sms", secret("1"))
	first := updatedAt(list()[0])
	f.noContent(f.a, "PUT", base+"/sms", secret("2"))
	got := list()
	if len(got) != 1 || got[0]["provider"] != "sms" || !updatedAt(got[0]).After(first) {
		t.Errorf("upsert: %v (age %v)", got, first)
	}
	if plain, err := Credential(context.Background(), f.d, testKey, f.a.ShopID, "sms"); err != nil || string(plain) != secret("2") {
		t.Errorf("save kora secret: %q %v", plain, err)
	}
	audits := f.str(`SELECT jsonb_agg(jsonb_build_array(staff_id, action, entity_type, entity_id, before, after) ORDER BY id)::text
		FROM audit_logs WHERE shop_id = $1 AND action LIKE 'credential.%'`, f.a.ShopID)
	var rows [][]any
	id := float64(f.a.ID)
	row := []any{id, "credential.set", "credential", nil, nil, map[string]any{"provider": "sms"}}
	if json.Unmarshal([]byte(audits), &rows) != nil || !reflect.DeepEqual(rows, [][]any{row, row}) {
		t.Errorf("audit: %s", audits)
	}
	alerts := f.str(`SELECT jsonb_agg(payload ORDER BY id)::text FROM jobs WHERE shop_id = $1 AND kind = 'alert.security'`, f.a.ShopID)
	var payloads []map[string]any
	want := map[string]any{"provider": "sms", "staff_id": id}
	if json.Unmarshal([]byte(alerts), &payloads) != nil || !reflect.DeepEqual(payloads, []map[string]any{want, want}) {
		t.Errorf("alert payload: %s", alerts)
	}

	// design er protiti provider DB CHECK e pass kore; list provider er kram e
	// 8.9 v1.66: sslcommerz er nijer shape
	f.noContent(f.a, "PUT", base+"/sslcommerz", `{"store_id":"s","store_passwd":"`+marker+`","sandbox":true}`)
	for _, p := range []string{"bkash", "nagad", "steadfast", "pathao", "redx"} {
		f.noContent(f.a, "PUT", base+"/"+p, secret(p))
	}
	var names []string
	for _, it := range list() {
		updatedAt(it)
		names = append(names, it["provider"].(string))
	}
	if want := []string{"bkash", "nagad", "pathao", "redx", "sms", "sslcommerz", "steadfast"}; !reflect.DeepEqual(names, want) {
		t.Errorf("list: %v", names)
	}
	// thik 64 KB chole
	fill := func(n int) string { return `{"k":"` + strings.Repeat("x", n-len(`{"k":""}`)) + `"}` }
	f.noContent(f.a, "PUT", base+"/redx", fill(64<<10))

	state := func() string {
		return f.str(`SELECT jsonb_agg(to_jsonb(c) ORDER BY shop_id, provider)::text FROM shop_credentials c`) +
			f.str(`SELECT count(*)::text FROM audit_logs`) + "/" + f.str(`SELECT count(*)::text FROM jobs`)
	}
	before := state()
	fail := func(name string, st httpx.Staff, method, path, body string, status int, want string) {
		t.Helper()
		code, b := f.call(st, method, path, body)
		bodies.WriteString(b)
		if code != status || !strings.Contains(b, want) {
			t.Errorf("%s: %d %.200s, chai %d %s", name, code, b, status, want)
		}
	}
	for _, p := range []string{"fax", "r2", "SMS"} {
		fail("ochena provider "+p, f.a, "PUT", base+"/"+p, secret("x"), 404, `"not_found"`)
	}
	fail("ochena provider, boro body", f.a, "PUT", base+"/fax", fill(64<<10+1), 404, `"not_found"`)
	fail("64 KB er beshi", f.a, "PUT", base+"/sms", fill(64<<10+1), 413, `"validation_failed"`)
	for name, body := range map[string]string{"khali body": "", "khali object": `{}`, "null": `null`, "string": `"` + marker + `"`,
		"array": `[{"k":"` + marker + `"}]`, "JSON na": marker + "=1", "duita value": secret("a") + secret("b"), "kata": `{"api_key":"` + marker} {
		fail(name, f.a, "PUT", base+"/sms", body, 400, `"secret":"invalid"`)
	}
	fail("sslcommerz sandbox chhara", f.a, "PUT", base+"/sslcommerz", `{"store_id":"s","store_passwd":"`+marker+`"}`, 400, `"secret":"invalid"`)
	for _, role := range []string{"admin", "staff", "vendor_owner", "vendor_staff"} {
		st := f.a
		st.Role = role
		fail(role+" PUT", st, "PUT", base+"/sms", secret("r"), 403, `"forbidden"`)
		fail(role+" GET", st, "GET", base, "", 403, `"forbidden"`)
	}
	// audit fail (ochena staff, FK) hole credential o rollback; 500 er log e secret na
	ghost := f.a
	ghost.ID = 999999
	fail("audit fail", ghost, "PUT", base+"/sms", secret("ghost"), 500, `"internal"`)
	if got := state(); got != before {
		t.Errorf("bhul request e bodlalo:\n%.2000s\n%.2000s", before, got)
	}

	if !strings.Contains(logs.String(), `"level":"ERROR"`) {
		t.Error("500 er log nai")
	}
	stored := f.str(`SELECT string_agg(encode(secret_enc, 'escape'), '') FROM shop_credentials`) +
		f.str(`SELECT jsonb_agg(to_jsonb(a))::text FROM audit_logs a`) + f.str(`SELECT jsonb_agg(to_jsonb(j))::text FROM jobs j`)
	for name, s := range map[string]string{"log": logs.String(), "response": bodies.String(), "database": stored} {
		if strings.Contains(s, marker) {
			t.Errorf("%s e secret", name)
		}
	}
}

package httpapi

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestK8sApplicationEntry(t *testing.T) {
	store, err := openTestStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	call := directoryCall(t, store, "admin-admin")
	call("POST", "projects", `{"name":"测试项目","code":"test"}`, 201)
	call("POST", "services", `{"name":"服务","code":"svc","projectId":"`+store.data.Projects[0].ID+`"}`, 201)
	base := map[string]any{
		"name": "应用", "kind": "k8s", "environment": "prod",
		"projectId": store.data.Projects[0].ID, "serviceId": store.data.Services[0].ID,
	}
	const console = "https://console.example.invalid/k8s/workload"
	for _, tc := range []struct {
		name, link string
		id         any
	}{
		{"missing URL", "", "123"},
		{"missing ID", console, nil},
		{"empty query ID", console + "?id=", "123"},
		{"ambiguous ID", console + "?id=123&id=123", "123"},
		{"mismatched ID", console + "?id=123", "321"},
		{"malformed query", console + "?id=123;id=321", "123"},
		{"invalid ID characters", console + "?id=123%2F456", nil},
		{"overlong ID", console, strings.Repeat("a", 65)},
		{"non-string ID", console, 123},
		{"unsafe URL", "javascript:alert(1)", "123"},
		{"embedded credentials", console + "?id=123&%74oken=fake", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base["url"], base["applicationId"] = tc.link, tc.id
			body, err := json.Marshal(base)
			if err != nil {
				t.Fatal(err)
			}
			call("POST", "entries", string(body), 400)
		})
	}
	delete(base, "applicationId")
	base["url"] = console + "?cluster=one&id=00042"
	body, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	call("POST", "entries", string(body), 201)
	item := store.data.Entries[0]
	if item.ApplicationID != "00042" || item.URL != base["url"] || item.ServiceID != base["serviceId"] {
		t.Fatal("expected URL, application ID with leading zeros and service association")
	}
	if !strings.Contains(call("GET", "services", "", 200), `"applicationId":"00042"`) {
		t.Fatal("service detail did not include the application ID")
	}
	path := "entries/" + item.ID
	update := func(payload, expected string) {
		t.Helper()
		call("PUT", path, payload, 200)
		if got := store.data.Entries[0].ApplicationID; got != expected {
			t.Fatalf("application ID = %q, want %q", got, expected)
		}
	}
	call("PUT", path, `{"applicationId":"999"}`, 400)
	update(`{"name":"新名称"}`, "00042")
	update(`{"url":"`+console+`?id=new-app"}`, "new-app")
	update(`{"applicationId":"","url":"`+console+`?id=55"}`, "55")
	update(`{"url":"`+console+`","applicationId":"test_APP-1.2"}`, "test_APP-1.2")
	update(`{"name":"手动填写 ID"}`, "test_APP-1.2")
	update(`{"kind":"platform"}`, "")
	update(`{"kind":"k8s","applicationId":"42","url":"`+console+`?id=42"}`, "42")
	update(`{"kind":"database","host":"db.example.invalid","port":3306,"engine":"mysql","databaseNames":"db"}`, "")
	update(`{"kind":"k8s"}`, "42")
	if e := store.data.Entries[0]; e.Port != 0 || e.Host != "" || e.Engine != "" || e.DatabaseNames != "" {
		t.Fatal("stale database fields on a K8s entry")
	}
}

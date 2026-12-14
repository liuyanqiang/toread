package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

func directoryCall(t *testing.T, s *store, user string) func(string, string, string, int) string {
	app := &application{store: s, sessions: map[string]session{}}
	router := app.router()
	app.sessions[user] = session{userID: user, expiresAt: time.Now().Add(time.Hour)}
	return func(method, path, payload string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/"+path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: cookieName, Value: user})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: expected %d, got %d (%s)", method, path, want, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
}

func TestDirectoryAPI(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state.json")
	s, err := openTestStore(file)
	if err != nil {
		t.Fatal(err)
	}
	directoryCall(t, s, "admin-admin")("POST", "projects", `{"name":"测试项目","code":"test"}`, 201)
	s.data.Roles = append(s.data.Roles, domain.Role{ID: "reader", Status: "enabled", PermissionKeys: []string{"projects.access", "entries.read"}})
	s.data.Admins = append(s.data.Admins, domain.Admin{ID: "reader", Status: "enabled", RoleIDs: []string{"reader"}})
	s.data.Admins = append(s.data.Admins, domain.Admin{ID: "no-role", Status: "enabled", RoleIDs: []string{}})
	body := `{"projectId":"` + s.data.Projects[0].ID + `","kind":"repository","environment":"test","name":"服务","url":"https://git.example.invalid/project"}`
	call := directoryCall(t, s, "anonymous")
	call("GET", "entries", "", 401)
	call = directoryCall(t, s, "no-role")
	call("GET", "entries", "", 403)
	call("GET", "dictionaries", "", 403)
	call = directoryCall(t, s, "reader")
	call("GET", "entries", "", 200)
	call("POST", "entries", body, 403)
	call("GET", "dictionaries/environment/options", "", 403)
	call("POST", "dictionary-items", "{}", 403)
	s.data.Roles[len(s.data.Roles)-1].PermissionKeys = []string{"iam.access", "dictionaries.read", "dictionaries.item_create"}
	call("GET", "dictionaries", "", 200)
	call("POST", "dictionaries", `{"name":"额外权限","code":"extra"}`, 403)
	call("POST", "dictionary-items", `{"dictionaryId":"dict-environment","name":"集成联调","value":"integration"}`, 201)
	call("PATCH", "dictionary-items/dict-environment-test/status", `{"status":"disabled"}`, 403)
	call = directoryCall(t, s, "admin-admin")
	db := `{"projectId":"` + s.data.Projects[0].ID + `","name":"联调库","kind":"database","environment":"integration","engine":"mysql","host":"db.example.invalid","port":3306,"databaseNames":"test_a, test_b","owner":"联调组","credentialRef":"测试条目"}`
	call("POST", "entries", strings.Replace(db, `"port":3306`, `"port":65536`, 1), 400)
	call("POST", "entries", strings.Replace(db, "mysql", "unknown", 1), 400)
	call("POST", "entries", db, 201)
	if strings.Contains(call("GET", "audit", "", 200), "测试条目") {
		t.Fatal("audit must not include credential references")
	}
	reopened, err := openTestStore(file)
	if err != nil {
		t.Fatal(err)
	}
	if e := reopened.data.Entries[0]; e.Environment != "integration" || e.DatabaseNames != "test_a, test_b" || e.Owner != "联调组" {
		t.Fatal("expected the new dictionary option and database details to persist")
	}
	var saved domain.Entry
	if err := json.Unmarshal([]byte(call("POST", "entries", body, 201)), &saved); err != nil {
		t.Fatal(err)
	}
	call("POST", "entries", strings.Replace(body, "https://", "https://user:fake@", 1), 400)
	call("POST", "entries", strings.Replace(body, "/project", "/project?%74oken=fake", 1), 400)
	for _, key := range []string{"ak", "sk", "access-key-id", "appKey", "secret_key"} {
		call("POST", "entries", strings.Replace(body, "/project", "/project?"+key+"=fake", 1), 400)
	}
	call("POST", "entries", strings.Replace(body, "{", `{"password":"fake",`, 1), 400)
	call("PUT", "entries/"+saved.ID, `{"status":"disabled"}`, 400)
	call("DELETE", "dictionary-items/dict-environment-test", "", 409)
	call("PATCH", "dictionary-items/dict-environment-test/status", `{"status":"disabled"}`, 200)
	call("POST", "entries", body, 400)
	call("PUT", "entries/"+saved.ID, `{"name":"保留历史选项"}`, 200)
	call("DELETE", "entries/"+saved.ID, "", 204)
	call("POST", "dictionaries", `{"name":"重复","code":"environment"}`, 409)
	var item domain.DictionaryItem
	newItem := `{"dictionaryId":"dict-environment","value":"01","name":"压测","sort":0}`
	if err := json.Unmarshal([]byte(call("POST", "dictionary-items", newItem, 201)), &item); err != nil {
		t.Fatal(err)
	}
	call("POST", "dictionary-items", newItem, 409)
	call("PUT", "dictionary-items/"+item.ID, `{"value":"02"}`, 400)
	call("PUT", "dictionary-items/"+item.ID, `{"dictionaryId":"dict-resource_type"}`, 400)
	options := call("GET", "dictionaries/environment/options", "", 200)
	if !strings.HasPrefix(options, `[{"label":"压测","value":"01"}`) || strings.Contains(options, `"test"`) {
		t.Fatal("expected sorted active options with stable string values")
	}
	call("PATCH", "dictionaries/dict-environment/status", `{"status":"disabled"}`, 200)
	if strings.TrimSpace(call("GET", "dictionaries/environment/options", "", 200)) != "[]" {
		t.Fatal("disabled type returned options")
	}
	call("DELETE", "dictionary-items/"+item.ID, "", 204)
	if s.data.Audit[0].Resource != "字典项" || s.data.Audit[0].Action != "删除" {
		t.Fatal("missing item audit")
	}
}

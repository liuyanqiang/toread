package httpapi

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

func TestProjectEmptyDirectory(t *testing.T) {
	s, err := openTestStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.data.Projects == nil || s.data.Services == nil || s.data.Entries == nil || len(s.data.Dictionaries) != 3 {
		t.Fatal("new stores must initialize all collections and retain the selector dictionaries")
	}
	if len(s.data.Admins) != 1 || s.data.Admins[0].Username != "admin" ||
		len(s.data.Roles) != 1 || s.data.Roles[0].ID != domain.OwnerRole || len(s.data.Audit) != 0 {
		t.Fatal("new stores must contain only the administrator, its role and no audit history")
	}
	call := directoryCall(t, s, "admin-admin")
	for _, path := range []string{"projects", "services", "entries"} {
		var response map[string]json.RawMessage
		if err := json.Unmarshal([]byte(call("GET", path, "", 200)), &response); err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"projects", "services", "entries"} {
			if string(response[field]) != "[]" {
				t.Fatalf("expected an empty %s list in %s", field, path)
			}
		}
	}
}

func TestProjectReadScopes(t *testing.T) {
	s, err := openTestStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	call := directoryCall(t, s, "admin-admin")
	call("POST", "projects", `{"name":"甲","code":"alpha"}`, 201)
	id := s.data.Projects[0].ID
	call("POST", "services", `{"name":"一","code":"first","projectId":"`+id+`"}`, 201)
	call("POST", "services", `{"name":"二","code":"second","projectId":"`+id+`"}`, 201)
	call("POST", "entries", `{"name":"对接","owner":"组","kind":"contact","environment":"shared","projectId":"`+id+`"}`, 201)
	for _, scope := range []string{"projects", "services", "entries"} {
		s.data.Roles = append(s.data.Roles, domain.Role{ID: scope, Status: "enabled", PermissionKeys: []string{"projects.access", scope + ".read"}})
		s.data.Admins = append(s.data.Admins, domain.Admin{ID: scope, Status: "enabled", RoleIDs: []string{scope}})
		call := directoryCall(t, s, scope)
		for _, other := range []string{"projects", "services", "entries"} {
			if other != scope {
				call("GET", other, "", 403)
			}
		}
		call("POST", scope, "{}", 403)
		var response struct {
			Projects []map[string]any                                   `json:"projects"`
			Services []map[string]any                                   `json:"services"`
			Entries  []domain.Entry                                     `json:"entries"`
			Options  map[string][]struct{ Label, Value, Status string } `json:"options"`
		}
		if err := json.Unmarshal([]byte(call("GET", scope, "", 200)), &response); err != nil {
			t.Fatal(err)
		}
		if len(response.Projects) != 1 || response.Services == nil || response.Entries == nil || response.Options == nil {
			t.Fatal("expected the four collections, including project selectors")
		}
		switch scope {
		case "projects":
			if response.Projects[0]["code"] == nil || len(response.Services)+len(response.Entries)+len(response.Options) != 0 {
				t.Fatal("project readers should see project details only")
			}
		case "services":
			if len(response.Projects[0]) != 3 || len(response.Services) != 2 || response.Services[0]["contact"] == nil ||
				len(response.Entries)+len(response.Options) != 0 {
				t.Fatal("service readers should see limited project options and no resources")
			}
		case "entries":
			if len(response.Projects[0]) != 3 || len(response.Services) != 2 || len(response.Services[0]) != 4 ||
				response.Services[0]["projectId"] != response.Projects[0]["id"] || len(response.Entries) == 0 || len(response.Options) != 3 {
				t.Fatal("entry readers should see selectors without project or service details")
			}
		}
	}
}

func TestProjectMutations(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state.json")
	s, err := openTestStore(file)
	if err != nil {
		t.Fatal(err)
	}
	call := directoryCall(t, s, "admin-admin")
	call("POST", "projects", `{"name":"甲","code":"alpha"}`, 201)
	other := s.data.Projects[0].ID
	call("POST", "services", `{"name":"课程服务","code":"course","projectId":"`+other+`"}`, 201)
	call("POST", "projects", `{"code":"new"}`, 400)
	call("POST", "projects", `{"name":"测试","code":"X"}`, 400)
	call("POST", "projects", `{"name":"测试","code":"test","owner":"`+strings.Repeat("人", 97)+`"}`, 400)
	call("POST", "projects", `{"name":"测试","code":"test","description":"token=fake"}`, 400)
	call("POST", "projects", `{"name":"测试","code":"test"}`, 201)
	p := s.data.Projects[0]
	call("POST", "projects", `{"name":"其他","code":"test"}`, 409)
	call("POST", "projects", `{"name":"测试","code":"other"}`, 409)
	call("PUT", "projects/"+p.ID, `{"code":"other"}`, 400)
	call("PUT", "projects/"+p.ID, `{"status":"disabled"}`, 400)
	call("POST", "services", `{"name":"课程服务","code":"course","projectId":"unknown"}`, 400)
	serviceBody := `{"name":"课程服务","code":"course","projectId":"` + p.ID + `"}`
	call("POST", "services", serviceBody, 201)
	v := s.data.Services[0]
	call("PUT", "services/"+v.ID, `{"contact":"密码：fake"}`, 400)
	call("POST", "services", strings.Replace(serviceBody, "course", "other", 1), 409)
	call("POST", "services", strings.Replace(serviceBody, "课程服务", "其他", 1), 409)
	call("PUT", "services/"+v.ID, `{"code":"other"}`, 400)
	call("PUT", "services/"+v.ID, `{"projectId":"`+other+`"}`, 400)
	call("DELETE", "projects/"+p.ID, "", 409)
	body := `{"name":"对接","owner":"组","kind":"contact","environment":"shared","projectId":"` + p.ID + `","serviceId":"` + v.ID + `"}`
	call("POST", "entries", strings.Replace(body, p.ID, other, 1), 400)
	call("POST", "entries", strings.Replace(body, "projectId", "project", 1), 400)
	call("POST", "entries", body, 201)
	e := s.data.Entries[0]
	if e.Project != p.Name || e.Service != v.Name {
		t.Fatal("link display names missing")
	}
	call("DELETE", "services/"+v.ID, "", 409)
	call("PUT", "projects/"+p.ID, `{"name":"新项目"}`, 200)
	call("PUT", "services/"+v.ID, `{"name":"新服务"}`, 200)
	reopened, err := openTestStore(file)
	if err != nil {
		t.Fatal(err)
	}
	if updated := reopened.data.Entries[0]; updated.Project != "新项目" || updated.Service != "新服务" ||
		updated.ProjectID != p.ID || updated.ServiceID != v.ID {
		t.Fatal("renaming must update linked display names and keep IDs")
	}
	call("PATCH", "services/"+v.ID+"/status", `{"status":"disabled"}`, 200)
	call("POST", "entries", body, 400)
	call("PUT", "entries/"+e.ID, `{"name":"保留历史服务"}`, 200)
	call("PATCH", "services/"+v.ID+"/status", `{"status":"enabled"}`, 200)
	call("PATCH", "projects/"+p.ID+"/status", `{"status":"disabled"}`, 200)
	call("POST", "entries", body, 400)
	call("POST", "services", serviceBody, 400)
	call("PUT", "entries/"+e.ID, `{"name":"保留历史项目"}`, 200)
	call("PATCH", "projects/"+p.ID+"/status", `{"status":"enabled"}`, 200)
	call("PUT", "entries/"+e.ID, `{"serviceId":null}`, 200)
	if s.data.Entries[0].ServiceID != "" || s.data.Entries[0].Service != "" {
		t.Fatal("expected a project-wide resource")
	}
	call("DELETE", "services/"+v.ID, "", 204)
	call("DELETE", "projects/"+p.ID, "", 409)
	call("DELETE", "entries/"+e.ID, "", 204)
	call("DELETE", "projects/"+p.ID, "", 204)
	if s.data.Audit[0].Resource != "项目" || s.data.Audit[0].Action != "删除" || s.data.Audit[2].Resource != "服务" {
		t.Fatal("missing project or service audit")
	}
}

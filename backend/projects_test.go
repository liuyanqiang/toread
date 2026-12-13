package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestProjectUpgrade(t *testing.T) {
	legacy := &state{
		Admins: []admin{}, Menus: []menu{}, Audit: []auditEntry{},
		Roles: []role{
			{ID: "reader", PermissionKeys: []string{"workspace.access", "entries.read", "entries.update"}},
			{ID: "other", PermissionKeys: []string{"workspace.access"}},
		},
		Modules: []module{{ID: "module-workspace", Code: "workspace", System: true, Status: "enabled"}},
	}
	installDirectory(legacy)
	legacy.Entries = []entry{
		{ID: "a", Project: "甲", Service: "同名服务", Name: "一", Status: "disabled"},
		{ID: "b", Project: "乙", Service: "同名服务", Name: "二"},
		{ID: "c", Project: "甲", Name: "三"},
		{ID: "d", Project: "甲", Service: "同名服务", Name: "四"},
	}
	file := filepath.Join(t.TempDir(), "state.json")
	if err := saveFixture(file, legacy); err != nil {
		t.Fatal(err)
	}
	upgraded, err := openTestStore(file)
	if err != nil {
		t.Fatal(err)
	}
	s := upgraded.data
	if len(s.Projects) != 2 || len(s.Services) != 2 || len(s.Entries) != len(legacy.Entries) {
		t.Fatal("unexpected project, service or entry count")
	}
	for i, e := range s.Entries {
		if e.ProjectID == "" || e.ServiceID == "" && e.Service != "" {
			t.Fatal("missing migrated reference")
		}
		e.ProjectID, e.ServiceID = "", ""
		if e != legacy.Entries[i] {
			t.Fatal("custom data changed")
		}
	}
	a, b, c, d := s.Entries[0], s.Entries[1], s.Entries[2], s.Entries[3]
	if a.ProjectID == b.ProjectID || a.ServiceID == b.ServiceID || a.ServiceID != d.ServiceID ||
		a.ProjectID != c.ProjectID || c.ServiceID != "" {
		t.Fatal("incorrect project or service grouping")
	}
	if !hasBuiltinMenu(s, "module-projects", "entries") ||
		!slices.Equal(s.Roles[0].PermissionKeys, []string{"workspace.access", "entries.read", "entries.update", "projects.access"}) ||
		!slices.Equal(s.Roles[1].PermissionKeys, legacy.Roles[1].PermissionKeys) {
		t.Fatal("migration changed the scope of existing grants")
	}
	reopened, err := openTestStore(file)
	if err != nil {
		t.Fatal(err)
	}
	installProjects(reopened.data)
	if !reflect.DeepEqual(s, reopened.data) {
		t.Fatal("migration must persist and be idempotent")
	}
}

func TestProjectMenuCollisions(t *testing.T) {
	s := &state{
		Modules: []module{{ID: "module-workspace", Code: "workspace", System: true, Status: "enabled"}},
		Menus:   []menu{{ID: "custom", Code: "services", ModuleID: "module-workspace", Status: "enabled"}},
		Roles:   []role{{PermissionKeys: []string{"workspace.access", "entries.read", "services.read"}}},
	}
	installDirectory(s)
	s.Entries = []entry{{ID: "a", Project: "甲", Service: "某服务", Name: "资源"}}
	disabled := s.clone()
	disabled.Modules[0].Status = "disabled"
	installProjects(disabled)
	if !hasBuiltinMenu(disabled, "module-workspace", "entries") || !slices.Equal(disabled.Roles[0].PermissionKeys, s.Roles[0].PermissionKeys) {
		t.Fatal("upgrading a disabled workspace must not activate previous directory grants")
	}
	conflict := s.clone()
	conflict.Modules = append(conflict.Modules, module{ID: "custom", Code: "projects"})
	installProjects(conflict)
	a := &access{keys: map[string]bool{"entries.read": true, "services.read": true, "projects.read": true}}
	if requireResourceKey(conflict, a, "entries", "read") != nil || requireResourceKey(conflict, a, "projects", "read") == nil ||
		!slices.Equal(s.Roles[0].PermissionKeys, conflict.Roles[0].PermissionKeys) {
		t.Fatal("a conflicting module must not repurpose custom grants or break the workspace directory")
	}
	installProjects(s)
	result := projectList(s, a).(map[string]any)
	if requireResourceKey(s, a, "services", "read") == nil || len(result["services"].([]service)) != 0 {
		t.Fatal("custom services.read granted access to built-in service details")
	}
}

func TestProjectUpgradePreservesCustomMenuTree(t *testing.T) {
	s := &state{Modules: []module{{ID: "module-workspace", Code: "workspace", System: true, Status: "enabled"}}}
	installDirectory(s)
	parent := "menu-entries"
	s.Menus = append(s.Menus, menu{ID: "custom", ModuleID: "module-workspace", Code: "custom", ParentID: &parent})
	installProjects(s)
	if !hasBuiltinMenu(s, "module-workspace", "entries") || hasBuiltinMenu(s, "module-projects", "entries") {
		t.Fatal("preserve the custom menu tree in the workspace")
	}
}

func TestProjectEmptyDirectory(t *testing.T) {
	s, err := openTestStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.data.Projects == nil || s.data.Services == nil || s.data.Entries == nil || len(s.data.Dictionaries) != 3 {
		t.Fatal("new stores must initialize all collections and retain the selector dictionaries")
	}
	if len(s.data.Admins) != 1 || s.data.Admins[0].Username != "admin" ||
		len(s.data.Roles) != 1 || s.data.Roles[0].ID != ownerRole || len(s.data.Audit) != 0 {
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
		s.data.Roles = append(s.data.Roles, role{ID: scope, Status: "enabled", PermissionKeys: []string{"projects.access", scope + ".read"}})
		s.data.Admins = append(s.data.Admins, admin{ID: scope, Status: "enabled", RoleIDs: []string{scope}})
		call := directoryCall(t, s, scope)
		for _, other := range []string{"projects", "services", "entries"} {
			if other != scope {
				call("GET", other, "", 403)
			}
		}
		call("POST", scope, "{}", 403)
		var response struct {
			Projects []map[string]any         `json:"projects"`
			Services []map[string]any         `json:"services"`
			Entries  []entry                  `json:"entries"`
			Options  map[string][]entryOption `json:"options"`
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

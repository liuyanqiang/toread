package service

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
)

func TestInitialState(t *testing.T) {
	password := security.NewToken()
	s, err := SeedState(password)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Admins) != 1 || s.Admins[0].Username != "admin" || !security.CheckPassword(password, s.Admins[0].PasswordDigest) {
		t.Fatal("expected only admin with the configured initial password")
	}
	if len(s.Roles) != 1 || s.Roles[0].ID != domain.OwnerRole || len(s.Admins[0].RoleIDs) != 1 || s.Admins[0].RoleIDs[0] != domain.OwnerRole {
		t.Fatal("admin should have the only initial role, super administrator")
	}
	if len(s.Projects)+len(s.Services)+len(s.Entries)+len(s.Audit) != 0 {
		t.Fatal("new installations must start without business data or audit records")
	}
}

// roundTrip models persistence across restarts for the legacy JSON upgrade tests.
func roundTrip(t *testing.T, original *domain.State) *domain.State {
	t.Helper()
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	next := &domain.State{}
	if err := json.Unmarshal(raw, next); err != nil {
		t.Fatal(err)
	}
	if next.Dictionaries == nil && next.DictionaryItems == nil && next.Entries == nil {
		InstallDirectory(next)
	}
	InstallProjects(next)
	return next
}

func TestDefaultEnvironments(t *testing.T) {
	s := &domain.State{}
	InstallDirectory(s)
	want := []entryOption{{"通用", "shared", "enabled"}, {"测试", "test", "enabled"}, {"生产", "prod", "enabled"}}
	if !slices.Equal(entryOptions(s)["environment"], want) {
		t.Fatal("fresh installations should offer only shared, test and production")
	}
}

func TestUpgradeDirectory(t *testing.T) {
	legacy := &domain.State{
		Admins: []domain.Admin{{ID: "one", Name: "保留账号", Status: "enabled", RoleIDs: []string{"reader"}}},
		Roles:  []domain.Role{{ID: "reader", Status: "enabled", PermissionKeys: []string{"iam.access"}}},
		Modules: []domain.Module{
			{ID: "module-iam", Code: "iam", System: true, Name: "权限管理", Description: "我的说明", Status: "enabled"},
			{ID: "module-workspace", Code: "workspace", System: true, Name: "工作台", Status: "enabled"},
		},
		Menus: []domain.Menu{}, Audit: []domain.AuditEntry{{ID: "event"}},
	}
	got := roundTrip(t, legacy)
	if got.Modules[0].Name != "系统管理" || got.Modules[0].Description != "我的说明" ||
		!slices.Equal(got.Roles[0].PermissionKeys, legacy.Roles[0].PermissionKeys) ||
		got.Admins[0].Name != "保留账号" || got.Audit[0].ID != "event" || len(got.Menus) != 4 || len(got.Entries) != 0 {
		t.Fatal("expected an additive upgrade without changing accounts, grants or audit data")
	}
	got.Modules[0].Name = "权限管理"
	got.Entries = []domain.Entry{}
	reopened := roundTrip(t, got)
	if reopened.Modules[0].Name != "权限管理" || len(reopened.Menus) != 4 || len(reopened.Entries) != 0 {
		t.Fatal("upgrade reapplied after a user edit")
	}
	legacy.Modules[0].Name = "自定义管理"
	legacy.Menus = []domain.Menu{{ID: "custom", Code: "entries", Path: "/custom", ModuleID: "module-workspace", Status: "enabled"}}
	InstallDirectory(legacy)
	InstallProjects(legacy)
	if legacy.Modules[0].Name != "自定义管理" || HasBuiltinMenu(legacy, "module-projects", "entries") ||
		RequireResourceKey(legacy, &Access{keys: map[string]bool{"entries.read": true}}, "entries", "read") == nil {
		t.Fatal("a custom menu must not acquire a new API")
	}
}

func TestProjectUpgrade(t *testing.T) {
	legacy := &domain.State{
		Admins: []domain.Admin{}, Menus: []domain.Menu{}, Audit: []domain.AuditEntry{},
		Roles: []domain.Role{
			{ID: "reader", PermissionKeys: []string{"workspace.access", "entries.read", "entries.update"}},
			{ID: "other", PermissionKeys: []string{"workspace.access"}},
		},
		Modules: []domain.Module{{ID: "module-workspace", Code: "workspace", System: true, Status: "enabled"}},
	}
	InstallDirectory(legacy)
	legacy.Entries = []domain.Entry{
		{ID: "a", Project: "甲", Service: "同名服务", Name: "一", Status: "disabled"},
		{ID: "b", Project: "乙", Service: "同名服务", Name: "二"},
		{ID: "c", Project: "甲", Name: "三"},
		{ID: "d", Project: "甲", Service: "同名服务", Name: "四"},
	}
	s := roundTrip(t, legacy)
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
	if !HasBuiltinMenu(s, "module-projects", "entries") ||
		!slices.Equal(s.Roles[0].PermissionKeys, []string{"workspace.access", "entries.read", "entries.update", "projects.access"}) ||
		!slices.Equal(s.Roles[1].PermissionKeys, legacy.Roles[1].PermissionKeys) {
		t.Fatal("migration changed the scope of existing grants")
	}
	reopened := roundTrip(t, s)
	if !reflect.DeepEqual(s, reopened) {
		t.Fatal("migration must persist and be idempotent")
	}
}

func TestProjectMenuCollisions(t *testing.T) {
	s := &domain.State{
		Modules: []domain.Module{{ID: "module-workspace", Code: "workspace", System: true, Status: "enabled"}},
		Menus:   []domain.Menu{{ID: "custom", Code: "services", ModuleID: "module-workspace", Status: "enabled"}},
		Roles:   []domain.Role{{PermissionKeys: []string{"workspace.access", "entries.read", "services.read"}}},
	}
	InstallDirectory(s)
	s.Entries = []domain.Entry{{ID: "a", Project: "甲", Service: "某服务", Name: "资源"}}
	disabled := s.Clone()
	disabled.Modules[0].Status = "disabled"
	InstallProjects(disabled)
	if !HasBuiltinMenu(disabled, "module-workspace", "entries") || !slices.Equal(disabled.Roles[0].PermissionKeys, s.Roles[0].PermissionKeys) {
		t.Fatal("upgrading a disabled workspace must not activate previous directory grants")
	}
	conflict := s.Clone()
	conflict.Modules = append(conflict.Modules, domain.Module{ID: "custom", Code: "projects"})
	InstallProjects(conflict)
	a := &Access{keys: map[string]bool{"entries.read": true, "services.read": true, "projects.read": true}}
	if RequireResourceKey(conflict, a, "entries", "read") != nil || RequireResourceKey(conflict, a, "projects", "read") == nil ||
		!slices.Equal(s.Roles[0].PermissionKeys, conflict.Roles[0].PermissionKeys) {
		t.Fatal("a conflicting module must not repurpose custom grants or break the workspace directory")
	}
	InstallProjects(s)
	result := projectList(s, a).(map[string]any)
	if RequireResourceKey(s, a, "services", "read") == nil || len(result["services"].([]domain.Service)) != 0 {
		t.Fatal("custom services.read granted access to built-in service details")
	}
}

func TestProjectUpgradePreservesCustomMenuTree(t *testing.T) {
	s := &domain.State{Modules: []domain.Module{{ID: "module-workspace", Code: "workspace", System: true, Status: "enabled"}}}
	InstallDirectory(s)
	parent := "menu-entries"
	s.Menus = append(s.Menus, domain.Menu{ID: "custom", ModuleID: "module-workspace", Code: "custom", ParentID: &parent})
	InstallProjects(s)
	if !HasBuiltinMenu(s, "module-workspace", "entries") || HasBuiltinMenu(s, "module-projects", "entries") {
		t.Fatal("preserve the custom menu tree in the workspace")
	}
}

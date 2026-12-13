package main

import (
	"slices"
	"testing"
)

func TestGovernanceMenusAndGrants(t *testing.T) {
	s, err := seedState(newToken())
	if err != nil {
		t.Fatal(err)
	}
	expected := []struct{ code, path string }{
		{"audit", "/audit"},
		{"login_logs", "/login-logs"},
	}
	visible := func(user admin) []navigationMenu {
		view := sessionView(s, accessFor(s, user)).(map[string]any)
		for _, group := range view["navigation"].([]navigationModule) {
			if group.ID == "module-governance" {
				return group.Menus
			}
		}
		return nil
	}
	menus := visible(s.Admins[0])
	if len(menus) != len(expected) {
		t.Fatalf("owner sees %d governance menus, want %d", len(menus), len(expected))
	}
	rows := iamTables(s)
	for i, want := range expected {
		got := menus[i]
		if !got.System || !got.Accessible || got.ParentID != nil || got.Code != want.code ||
			got.ID != "menu-"+want.code || got.Path != want.path || len(got.Actions) != 0 {
			t.Errorf("unexpected governance menu at position %d: %+v", i, got)
		}
		p := rows.permissions[want.code+".read"]
		if p.kind != "menu" || p.menuID != got.ID || p.moduleID != "module-governance" || p.status != "enabled" {
			t.Errorf("missing menu permission for %s", want.code)
		}
	}

	reader := admin{ID: "reader", Status: "enabled", RoleIDs: []string{"reader"}}
	s.Roles = append(s.Roles, role{ID: "reader", Status: "enabled"})
	for _, test := range []struct {
		grants []string
		want   []string
	}{
		{[]string{"governance.access", "audit.read"}, []string{"audit"}},
		{[]string{"governance.access", "login_logs.read"}, []string{"login_logs"}},
		{[]string{"governance.access", "login_logs.read", "audit.read"}, []string{"audit", "login_logs"}},
		{[]string{"governance.access"}, nil},
		{[]string{"audit.read"}, nil},
		{[]string{"login_logs.read"}, nil},
	} {
		s.Roles[len(s.Roles)-1].PermissionKeys = test.grants
		var codes []string
		for _, m := range visible(reader) {
			codes = append(codes, m.Code)
		}
		if !slices.Equal(codes, test.want) {
			t.Errorf("grants %v showed %v, want %v", test.grants, codes, test.want)
		}
	}
}

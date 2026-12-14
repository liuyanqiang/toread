package mysql

import (
	"testing"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

func TestGovernanceMenuPermissions(t *testing.T) {
	const moduleID = "module-governance"
	s := &domain.State{
		Modules: []domain.Module{{ID: moduleID, Code: "governance", Status: "enabled"}},
		Menus: []domain.Menu{
			{ID: "menu-audit", ModuleID: moduleID, Code: "audit", Status: "enabled"},
			{ID: "menu-login_logs", ModuleID: moduleID, Code: "login_logs", Status: "enabled"},
		},
	}
	rows := iamTables(s)
	for _, m := range s.Menus {
		p := rows.permissions[m.Code+".read"]
		if p.kind != "menu" || p.menuID != m.ID || p.moduleID != moduleID || p.status != "enabled" {
			t.Errorf("missing menu permission for %s", m.Code)
		}
	}
}

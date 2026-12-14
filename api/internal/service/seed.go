package service

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
)

func SeedState(initialPassword string) (*domain.State, error) {
	if initialPassword == "" || jsStringLength(initialPassword) > 128 {
		return nil, errors.New("set ADMIN_INITIAL_PASSWORD for first initialization (1 to 128 characters)")
	}
	modules := []domain.Module{
		{ID: "module-workspace", Name: "工作台", Code: "workspace", Description: "查看系统概览与近期动态", Icon: "dashboard", Sort: 10},
		{ID: "module-iam", Name: "系统管理", Code: "iam", Description: systemDescription, Icon: "setting", Sort: 20},
		{ID: "module-governance", Name: "系统治理", Code: "governance", Description: "查看后台操作与权限变更记录", Icon: "audit", Sort: 30},
	}
	for i := range modules {
		modules[i].Status = "enabled"
		modules[i].System = true
	}

	lifecycle := []domain.MenuAction{{Code: "create", Name: "新建"}, {Code: "update", Name: "编辑"}, {Code: "toggle", Name: "启用与停用"}, {Code: "delete", Name: "删除"}}
	menus := []domain.Menu{
		{ModuleID: "module-workspace", Name: "概览", Code: "dashboard", Icon: "dashboard", Sort: 10, Actions: []domain.MenuAction{}},
		{ModuleID: "module-iam", Name: "管理员", Code: "admins", Icon: "team", Sort: 10, Actions: slices.Insert(slices.Clone(lifecycle), 2, domain.MenuAction{Code: "assign", Name: "分配角色"})},
		{ModuleID: "module-iam", Name: "角色管理", Code: "roles", Icon: "safety", Sort: 20, Actions: slices.Insert(slices.Clone(lifecycle), 2, domain.MenuAction{Code: "grant", Name: "配置权限"})},
		{ModuleID: "module-iam", Name: "模块管理", Code: "modules", Icon: "app", Sort: 30, Actions: slices.Clone(lifecycle)},
		{ModuleID: "module-iam", Name: "菜单管理", Code: "menus", Icon: "menu", Sort: 40, Actions: slices.Clone(lifecycle)},
		{ModuleID: "module-governance", Name: "操作日志", Code: "audit", Icon: "audit", Sort: 10, Actions: []domain.MenuAction{}},
		{ModuleID: "module-governance", Name: "登录日志", Code: "login_logs", Path: "/login-logs", Icon: "login", Sort: 20, Actions: []domain.MenuAction{}},
	}
	for i := range menus {
		entry := &menus[i]
		entry.ID = "menu-" + entry.Code
		if entry.Path == "" {
			entry.Path = "/" + entry.Code
		}
		entry.Status = "enabled"
		entry.System = true
	}

	digest, err := security.PasswordHash(initialPassword)
	if err != nil {
		return nil, err
	}
	owner := domain.Admin{
		ID: "admin-admin", Username: "admin", Name: "系统管理员", RoleIDs: []string{domain.OwnerRole},
		CreatedAt: timestamp(), Status: "enabled", System: true, PasswordDigest: digest,
	}
	roleAdmin := domain.Role{
		ID: domain.OwnerRole, Name: "超级管理员", Code: "super_admin", Description: "拥有系统全部权限",
		PermissionKeys: []string{}, Status: "enabled", System: true,
	}
	data := &domain.State{Admins: []domain.Admin{owner}, Roles: []domain.Role{roleAdmin}, Modules: modules, Menus: menus, Audit: []domain.AuditEntry{}}
	InstallDirectory(data)
	InstallProjects(data)
	return data, nil
}

const systemDescription = "管理后台账号、角色、菜单权限和数据字典"

func entryActions() []domain.MenuAction {
	return []domain.MenuAction{
		{Code: "create", Name: "新建"}, {Code: "update", Name: "编辑"}, {Code: "toggle", Name: "启用与停用"}, {Code: "delete", Name: "删除"},
		{Code: "credential_view", Name: "查看资源凭据（管理员和超管）"}, {Code: "credential_edit", Name: "管理资源凭据（仅超管）"},
	}
}

// Keep built-in menu IDs and codes stable across installations.
func InstallDirectory(s *domain.State) {
	if !slices.ContainsFunc(s.Modules, func(m domain.Module) bool { return m.Name == "系统管理" }) {
		for i := range s.Modules {
			m := &s.Modules[i]
			if m.System && m.ID == "module-iam" && m.Code == "iam" && m.Name == "权限管理" {
				m.Name = "系统管理"
				if m.Description == "管理后台账号、角色与授权资源" {
					m.Description = systemDescription
				}
				if m.Icon == "safety" {
					m.Icon = "setting"
				}
			}
		}
	}
	addDirectoryMenu(s, domain.Menu{
		ModuleID: "module-workspace", Name: "项目资源", Code: "entries", Icon: "folder", Sort: 20,
		Actions: entryActions(),
	})
	addDirectoryMenu(s, domain.Menu{
		ModuleID: "module-iam", Name: "数据字典", Code: "dictionaries", Icon: "book", Sort: 50,
		Actions: []domain.MenuAction{
			{Code: "create", Name: "新建类型"}, {Code: "update", Name: "编辑类型"}, {Code: "toggle", Name: "启停类型"}, {Code: "delete", Name: "删除类型"},
			{Code: "item_create", Name: "新建字典项"}, {Code: "item_update", Name: "编辑字典项"}, {Code: "item_toggle", Name: "启停字典项"}, {Code: "item_delete", Name: "删除字典项"},
		},
	})

	add := func(code, name, description string, options ...[2]string) {
		id := "dict-" + code
		s.Dictionaries = append(s.Dictionaries, domain.Dictionary{
			ID: id, Code: code, Name: name, Description: description, Sort: (len(s.Dictionaries) + 1) * 10, Status: "enabled",
		})
		for i, option := range options {
			s.DictionaryItems = append(s.DictionaryItems, domain.DictionaryItem{
				ID: id + "-" + option[0], DictionaryID: id, Name: option[1], Value: option[0],
				Sort: (i + 1) * 10, Status: "enabled",
			})
		}
	}
	add("environment", "部署环境", "项目资源所在的环境，跨环境的入口选通用。",
		[2]string{"shared", "通用"}, [2]string{"test", "测试"}, [2]string{"prod", "生产"})
	add("resource_type", "资源类型", "决定项目资源表单中的链接、部署应用、模型、数据库和对接人字段。",
		[2]string{"repository", "代码仓库"}, [2]string{"monitor", "监控"}, [2]string{"database", "数据库"},
		[2]string{"ticket", "工单"}, [2]string{"contact", "服务对接"}, [2]string{"document", "文档"},
		[2]string{"platform", "平台入口"}, [2]string{"log", "日志"}, [2]string{"k8s", "K8s 应用"},
		[2]string{"ai_application", "AI 应用"}, [2]string{"security_audit", "安全审核"})
	add("database_engine", "数据库类型", "登记数据库连接信息时可选的引擎。",
		[2]string{"mysql", "MySQL"}, [2]string{"postgresql", "PostgreSQL"},
		[2]string{"redis", "Redis"}, [2]string{"mongodb", "MongoDB"},
		[2]string{"starrocks", "StarRocks"}, [2]string{"oceanbase", "OceanBase"},
		[2]string{"elasticsearch", "Elasticsearch"}, [2]string{"milvus", "Milvus"}, [2]string{"clickhouse", "ClickHouse"})

	s.Entries = resourceSlice(s.Entries)
}

func addDirectoryMenu(s *domain.State, item domain.Menu) {
	item.ID, item.Path = "menu-"+item.Code, "/"+item.Code
	item.System, item.Status = true, "enabled"
	if !slices.ContainsFunc(s.Modules, func(m domain.Module) bool { return m.ID == item.ModuleID && m.System }) {
		return
	}
	// Never reinterpret an existing custom menu or its grants as a built-in API.
	for _, old := range s.Menus {
		if old.Code == item.Code || old.ID == item.ID || strings.EqualFold(old.Path, item.Path) ||
			old.ModuleID == item.ModuleID && old.ParentID == nil && old.Name == item.Name {
			return
		}
	}
	s.Menus = append(s.Menus, item)
}

func installProjectMenus(s *domain.State) {
	mod := domain.Module{
		ID: "module-projects", Code: "projects", Name: "项目管理", Description: "管理项目、服务与各环境的资源",
		Icon: "project", Sort: 15, System: true, Status: "enabled",
	}
	// A custom projects.access grant must never become a built-in module grant.
	for _, other := range s.Modules {
		if other.ID == mod.ID || other.Code == mod.Code || other.Name == mod.Name {
			return
		}
	}
	s.Modules = append(s.Modules, mod)
	moveWorkspaceEntries(s, mod)
	lifecycle := []domain.MenuAction{{Code: "create", Name: "新建"}, {Code: "update", Name: "编辑"}, {Code: "toggle", Name: "启用与停用"}, {Code: "delete", Name: "删除"}}
	addDirectoryMenu(s, domain.Menu{
		ModuleID: mod.ID, Name: "项目列表", Code: "projects", Icon: "project", Sort: 10, Actions: slices.Clone(lifecycle),
	})
	addDirectoryMenu(s, domain.Menu{
		ModuleID: mod.ID, Name: "服务管理", Code: "services", Icon: "service", Sort: 20, Actions: slices.Clone(lifecycle),
	})
	addDirectoryMenu(s, domain.Menu{
		ModuleID: mod.ID, Name: "项目资源", Code: "entries", Icon: "folder", Sort: 30, Actions: entryActions(),
	})
}

func moveWorkspaceEntries(s *domain.State, target domain.Module) {
	if !HasBuiltinMenu(s, "module-workspace", "entries") {
		return
	}
	// Preserve custom parent/child trees, and never activate a previously
	// inaccessible directory by moving it out of a disabled workspace.
	workspaceEnabled := slices.ContainsFunc(s.Modules, func(m domain.Module) bool {
		return m.ID == "module-workspace" && m.System && m.Code == "workspace" && m.Status == "enabled"
	})
	hasChildren := slices.ContainsFunc(s.Menus, func(m domain.Menu) bool {
		return m.ParentID != nil && *m.ParentID == "menu-entries"
	})
	if !workspaceEnabled || hasChildren {
		return
	}
	for i := range s.Menus {
		m := &s.Menus[i]
		if m.ID == "menu-entries" {
			m.ModuleID = target.ID
			if m.Sort == 20 {
				m.Sort = 30
			}
		}
	}
	accessKey := domain.ModuleKey(target)
	for i := range s.Roles {
		keys := s.Roles[i].PermissionKeys
		if slices.Contains(keys, "workspace.access") && slices.Contains(keys, "entries.read") && !slices.Contains(keys, accessKey) {
			s.Roles[i].PermissionKeys = append(keys, accessKey)
		}
	}
}

// The pre-project directory stored only labels. Group equal service names
// within a project, leaving project-wide entries without a service reference.
func InstallProjects(s *domain.State) {
	if s.Projects != nil || s.Services != nil {
		return
	}
	installProjectMenus(s)
	s.Entries = resourceSlice(s.Entries)
	s.Projects, s.Services = []domain.Project{}, []domain.Service{}
	projects := make(map[string]string)
	services := make(map[[2]string]string)
	for i := range s.Entries {
		e := &s.Entries[i]
		if projects[e.Project] == "" {
			p := domain.Project{ID: newID(), Name: e.Project, Code: fmt.Sprintf("project-%d", len(projects)+1), Status: "enabled"}
			s.Projects = append(s.Projects, p)
			projects[e.Project] = p.ID
		}
		e.ProjectID = projects[e.Project]
		if e.Service == "" {
			continue
		}
		key := [2]string{e.ProjectID, e.Service}
		if services[key] == "" {
			v := domain.Service{ID: newID(), ProjectID: e.ProjectID, Name: e.Service, Code: fmt.Sprintf("service-%d", len(services)+1), Status: "enabled"}
			s.Services = append(s.Services, v)
			services[key] = v.ID
		}
		e.ServiceID = services[key]
	}
}

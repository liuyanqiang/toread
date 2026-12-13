package main

import (
	"fmt"
	"slices"
	"strings"
)

const systemDescription = "管理后台账号、角色、菜单权限和数据字典"

func entryActions() []menuAction {
	return []menuAction{
		{"create", "新建"}, {"update", "编辑"}, {"toggle", "启用与停用"}, {"delete", "删除"},
		{"credential_view", "查看资源凭据（仅超管）"}, {"credential_edit", "管理资源凭据（仅超管）"},
	}
}

// Keep built-in menu IDs and codes stable across installations.
func installDirectory(s *state) {
	if !slices.ContainsFunc(s.Modules, func(m module) bool { return m.Name == "系统管理" }) {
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
	addDirectoryMenu(s, menu{
		ModuleID: "module-workspace", Name: "项目资源", Code: "entries", Icon: "folder", Sort: 20,
		Actions: entryActions(),
	})
	addDirectoryMenu(s, menu{
		ModuleID: "module-iam", Name: "数据字典", Code: "dictionaries", Icon: "book", Sort: 50,
		Actions: []menuAction{
			{"create", "新建类型"}, {"update", "编辑类型"}, {"toggle", "启停类型"}, {"delete", "删除类型"},
			{"item_create", "新建字典项"}, {"item_update", "编辑字典项"}, {"item_toggle", "启停字典项"}, {"item_delete", "删除字典项"},
		},
	})

	add := func(code, name, description string, options ...[2]string) {
		id := "dict-" + code
		s.Dictionaries = append(s.Dictionaries, dictionary{
			ID: id, Code: code, Name: name, Description: description, Sort: (len(s.Dictionaries) + 1) * 10, Status: "enabled",
		})
		for i, option := range options {
			s.DictionaryItems = append(s.DictionaryItems, dictionaryItem{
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

func addDirectoryMenu(s *state, item menu) {
	item.ID, item.Path = "menu-"+item.Code, "/"+item.Code
	item.System, item.Status = true, "enabled"
	if !slices.ContainsFunc(s.Modules, func(m module) bool { return m.ID == item.ModuleID && m.System }) {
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

func installProjectMenus(s *state) {
	mod := module{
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
	lifecycle := []menuAction{{"create", "新建"}, {"update", "编辑"}, {"toggle", "启用与停用"}, {"delete", "删除"}}
	addDirectoryMenu(s, menu{
		ModuleID: mod.ID, Name: "项目列表", Code: "projects", Icon: "project", Sort: 10, Actions: slices.Clone(lifecycle),
	})
	addDirectoryMenu(s, menu{
		ModuleID: mod.ID, Name: "服务管理", Code: "services", Icon: "service", Sort: 20, Actions: slices.Clone(lifecycle),
	})
	addDirectoryMenu(s, menu{
		ModuleID: mod.ID, Name: "项目资源", Code: "entries", Icon: "folder", Sort: 30, Actions: entryActions(),
	})
}

func moveWorkspaceEntries(s *state, target module) {
	if !hasBuiltinMenu(s, "module-workspace", "entries") {
		return
	}
	// Preserve custom parent/child trees, and never activate a previously
	// inaccessible directory by moving it out of a disabled workspace.
	workspaceEnabled := slices.ContainsFunc(s.Modules, func(m module) bool {
		return m.ID == "module-workspace" && m.System && m.Code == "workspace" && m.Status == "enabled"
	})
	hasChildren := slices.ContainsFunc(s.Menus, func(m menu) bool {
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
	accessKey := moduleKey(target)
	for i := range s.Roles {
		keys := s.Roles[i].PermissionKeys
		if slices.Contains(keys, "workspace.access") && slices.Contains(keys, "entries.read") && !slices.Contains(keys, accessKey) {
			s.Roles[i].PermissionKeys = append(keys, accessKey)
		}
	}
}

// The pre-project directory stored only labels. Group equal service names
// within a project, leaving project-wide entries without a service reference.
func installProjects(s *state) {
	if s.Projects != nil || s.Services != nil {
		return
	}
	installProjectMenus(s)
	s.Entries = resourceSlice(s.Entries)
	s.Projects, s.Services = []project{}, []service{}
	projects := make(map[string]string)
	services := make(map[[2]string]string)
	for i := range s.Entries {
		e := &s.Entries[i]
		if projects[e.Project] == "" {
			p := project{ID: newID(), Name: e.Project, Code: fmt.Sprintf("project-%d", len(projects)+1), Status: "enabled"}
			s.Projects = append(s.Projects, p)
			projects[e.Project] = p.ID
		}
		e.ProjectID = projects[e.Project]
		if e.Service == "" {
			continue
		}
		key := [2]string{e.ProjectID, e.Service}
		if services[key] == "" {
			v := service{ID: newID(), ProjectID: e.ProjectID, Name: e.Service, Code: fmt.Sprintf("service-%d", len(services)+1), Status: "enabled"}
			s.Services = append(s.Services, v)
			services[key] = v.ID
		}
		e.ServiceID = services[key]
	}
}

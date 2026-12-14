package service

import (
	"slices"
	"strings"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

func updateModuleDetails(s *domain.State, next domain.Module, input map[string]any) (domain.Module, error) {
	previousCode := next.Code
	f := resourceForm{input: input}
	next.Name = f.text("name", next.Name, "模块名称", 64, true)
	next.Code = f.code("code", next.Code, "模块标识")
	next.Description = f.text("description", next.Description, "描述", 255, false)
	next.Icon = f.text("icon", next.Icon, "图标", 32, false)
	next.Sort = f.sort(next.Sort)
	if f.err != nil {
		return next, f.err
	}
	if previousCode != "" && previousCode != next.Code {
		return next, invalidResource("已创建的模块标识不能修改")
	}
	if err := uniqueResourceValue(s.Modules, next, "模块名称", func(item domain.Module) string { return item.Name }); err != nil {
		return next, err
	}
	return next, uniqueResourceValue(s.Modules, next, "模块标识", func(item domain.Module) string { return item.Code })
}

func parseMenuActions(value any) ([]domain.MenuAction, error) {
	list, ok := value.([]any)
	if !ok || len(list) > 40 {
		return nil, invalidResource("一个菜单最多可以配置 40 个操作")
	}
	actions := make([]domain.MenuAction, 0, len(list))
	seen := make(map[string]bool, len(list))
	duplicate := false
	for _, raw := range list {
		item, ok := raw.(map[string]any)
		if !ok {
			return nil, invalidResource("操作权限格式错误")
		}
		f := resourceForm{input: item}
		code := f.code("code", "", "操作标识")
		if code == "read" || code == "access" {
			return nil, invalidResource("read 和 access 为系统保留的操作标识")
		}
		name := f.text("name", nil, "操作名称", 64, true)
		if f.err != nil {
			return nil, f.err
		}
		actions = append(actions, domain.MenuAction{Code: code, Name: name})
		duplicate = duplicate || seen[code]
		seen[code] = true
	}
	if duplicate {
		return nil, invalidResource("操作标识不能重复")
	}
	return actions, nil
}

func sameParent(first, second *string) bool {
	if first == nil || second == nil {
		return first == second
	}
	return *first == *second
}

func checkMenuParents(s *domain.State, next domain.Menu) error {
	seen := map[string]bool{next.ID: true}
	for id := next.ParentID; id != nil; {
		index := slices.IndexFunc(s.Menus, func(item domain.Menu) bool { return item.ID == *id })
		if index < 0 || s.Menus[index].ModuleID != next.ModuleID {
			return invalidResource("请选择同一模块内的父级菜单")
		}
		if seen[*id] {
			return invalidResource("不能选择当前菜单或其子菜单作为父级")
		}
		seen[*id] = true
		id = s.Menus[index].ParentID
	}
	return nil
}

func hasResourceGrants(s *domain.State, keys []string) bool {
	for _, item := range s.Roles {
		for _, key := range item.PermissionKeys {
			if slices.Contains(keys, key) {
				return true
			}
		}
	}
	return false
}

func menuGrantKeys(item domain.Menu) []string {
	keys := make([]string, 0, len(item.Actions)+1)
	keys = append(keys, domain.MenuKey(item))
	for _, action := range item.Actions {
		keys = append(keys, domain.ActionKey(item, action.Code))
	}
	return keys
}

func checkMenuUpdate(s *domain.State, old, next domain.Menu) error {
	if old.Code == "" {
		return nil
	}
	if old.Code != next.Code {
		return invalidResource("已创建的菜单标识不能修改")
	}
	if old.System && (old.ModuleID != next.ModuleID || !sameParent(old.ParentID, next.ParentID) || old.Path != next.Path || !slices.Equal(old.Actions, next.Actions)) {
		return resourceForbidden("系统菜单的模块、层级、路由和操作权限为固定配置")
	}

	nextKeys := menuGrantKeys(next)
	var removed []string
	for _, key := range menuGrantKeys(old)[1:] {
		if !slices.Contains(nextKeys, key) {
			removed = append(removed, key)
		}
	}
	if hasResourceGrants(s, removed) {
		return resourceConflict("请先从角色中移除这些操作的授权")
	}
	if next.ModuleID != old.ModuleID {
		if slices.ContainsFunc(s.Menus, func(item domain.Menu) bool { return sameParent(item.ParentID, &old.ID) }) {
			return resourceConflict("请先迁移该菜单下的子菜单")
		}
		if hasResourceGrants(s, menuGrantKeys(old)) {
			return resourceConflict("请先从角色中移除该菜单的授权，再变更所属模块")
		}
	}
	return nil
}

func updateMenuDetails(s *domain.State, old domain.Menu, input map[string]any) (domain.Menu, error) {
	next := old
	f := resourceForm{input: input}
	next.Name = f.text("name", next.Name, "菜单名称", 64, true)
	next.Code = f.code("code", next.Code, "菜单标识")
	next.ModuleID = f.text("moduleId", next.ModuleID, "所属模块", 64, true)
	if parent, present := input["parentId"]; present && f.err == nil {
		next.ParentID = nil
		if parent != nil {
			id, err := resourceString(parent, "父级菜单", 64, true)
			f.err = err
			next.ParentID = &id
		}
	}
	next.Path = f.text("path", next.Path, "菜单路由", 180, false)
	if f.err == nil && next.Path != "" && (!menuPathPattern.MatchString(next.Path) || reservedPathPattern.MatchString(next.Path)) {
		return next, invalidResource("请输入站内路由，例如 /reports/overview")
	}
	next.Icon = f.text("icon", next.Icon, "图标", 32, false)
	next.Sort = f.sort(next.Sort)
	if f.err != nil {
		return next, f.err
	}
	if actions := input["actions"]; actions != nil {
		var err error
		next.Actions, err = parseMenuActions(actions)
		if err != nil {
			return next, err
		}
	}
	if !slices.ContainsFunc(s.Modules, func(item domain.Module) bool { return item.ID == next.ModuleID }) {
		return next, invalidResource("所属模块不存在")
	}
	if next.Path == "" && len(next.Actions) != 0 {
		return next, invalidResource("目录型菜单不包含操作权限，请填写菜单路由")
	}
	if err := checkMenuParents(s, next); err != nil {
		return next, err
	}
	if err := checkMenuUpdate(s, old, next); err != nil {
		return next, err
	}
	if err := uniqueResourceValue(s.Menus, next, "菜单标识", func(item domain.Menu) string { return item.Code }); err != nil {
		return next, err
	}
	if next.Path != "" && slices.ContainsFunc(s.Menus, func(item domain.Menu) bool {
		return item.ID != next.ID && strings.EqualFold(item.Path, next.Path)
	}) {
		return next, resourceConflict("菜单路由已存在")
	}
	if slices.ContainsFunc(s.Menus, func(item domain.Menu) bool {
		return item.ID != next.ID && item.ModuleID == next.ModuleID && sameParent(item.ParentID, next.ParentID) && item.Name == next.Name
	}) {
		return next, resourceConflict("同级菜单已使用该名称")
	}
	return next, nil
}

func (m resourceMutation) module(next domain.Module) (domain.Module, error) {
	var err error
	switch m.operation {
	case "create":
		next.ID, next.Icon, next.Sort = newID(), "app", 100
		next.Status, err = parseResourceStatus(fieldOr(m.input, "status", "enabled"))
		if err != nil {
			return next, err
		}
	case "toggle":
		next.Status, err = parseResourceStatus(m.input["status"])
		return next, err
	}
	return updateModuleDetails(m.state, next, m.input)
}

func (m resourceMutation) menu(next domain.Menu) (domain.Menu, error) {
	var err error
	switch m.operation {
	case "create":
		next.ID, next.Icon, next.Sort, next.Actions = newID(), "menu", 100, []domain.MenuAction{}
		next.Status, err = parseResourceStatus(fieldOr(m.input, "status", "enabled"))
		if err != nil {
			return next, err
		}
	case "toggle":
		next.Status, err = parseResourceStatus(m.input["status"])
		return next, err
	}
	return updateMenuDetails(m.state, next, m.input)
}

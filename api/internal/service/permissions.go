package service

import (
	"cmp"
	"maps"
	"slices"

	"github.com/liuyanqiang/toread/api/internal/domain"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type Access struct {
	user  domain.Admin
	owner bool
	keys  map[string]bool
}

type permission struct {
	module   domain.Module
	menu     *domain.Menu
	requires []string
	order    int
}

func (a *Access) UserID() string { return a.user.ID }

func HasBuiltinMenu(s *domain.State, moduleID, code string) bool {
	return slices.ContainsFunc(s.Menus, func(item domain.Menu) bool {
		return item.System && item.ModuleID == moduleID && item.ID == "menu-"+code && item.Code == code
	})
}

func permissionCatalog(s *domain.State) map[string]permission {
	catalog := make(map[string]permission, len(s.Modules)+len(s.Menus))
	modulesByID := make(map[string]domain.Module, len(s.Modules))
	for _, item := range s.Modules {
		modulesByID[item.ID] = item
		catalog[domain.ModuleKey(item)] = permission{module: item, order: len(catalog)}
	}
	for i := range s.Menus {
		item := &s.Menus[i]
		parentModule, exists := modulesByID[item.ModuleID]
		if !exists {
			continue
		}
		accessKey, readKey := domain.ModuleKey(parentModule), domain.MenuKey(*item)
		catalog[readKey] = permission{
			module: parentModule, menu: item, requires: []string{accessKey}, order: len(catalog),
		}
		for _, action := range item.Actions {
			catalog[domain.ActionKey(*item, action.Code)] = permission{
				module: parentModule, menu: item, requires: []string{accessKey, readKey}, order: len(catalog),
			}
		}
	}
	return catalog
}

func permissionKeyOrder(s *domain.State) []string {
	catalog := permissionCatalog(s)
	keys := slices.AppendSeq(make([]string, 0, len(catalog)), maps.Keys(catalog))
	slices.SortFunc(keys, func(left, right string) int {
		return cmp.Compare(catalog[left].order, catalog[right].order)
	})
	return keys
}

func parentMenu(item *domain.Menu, byID map[string]*domain.Menu) *domain.Menu {
	if item.ParentID == nil {
		return nil
	}
	return byID[*item.ParentID]
}

func activeMenu(item *domain.Menu, byID map[string]*domain.Menu) bool {
	visited := make(map[string]bool)
	for current := item; current != nil; current = parentMenu(current, byID) {
		if current.Status != "enabled" || visited[current.ID] {
			return false
		}
		if current.ParentID != nil && parentMenu(current, byID) == nil {
			return false
		}
		visited[current.ID] = true
	}
	return true
}

func containsPermissions(keys map[string]bool, required []string) bool {
	for _, key := range required {
		if !keys[key] {
			return false
		}
	}
	return true
}

// Credential permissions follow administrator roles, never free-form grants.
const GeneralAdminCode = "general_admin"

func credentialPermission(key string) bool {
	return key == "entries.credential_view" || key == "entries.credential_edit"
}

func AccessFor(s *domain.State, user domain.Admin) *Access {
	result := &Access{user: user, keys: make(map[string]bool)}
	assigned := make(map[string]bool)
	var generalAdmin bool
	for _, role := range s.Roles {
		if role.Status != "enabled" || !slices.Contains(user.RoleIDs, role.ID) {
			continue
		}
		if role.ID == domain.OwnerRole {
			result.owner = true
		}
		if role.Code == GeneralAdminCode {
			generalAdmin = true
		}
		for _, key := range role.PermissionKeys {
			assigned[key] = true
		}
	}
	byID := domain.MenusByID(s)
	for key, entry := range permissionCatalog(s) {
		if entry.module.Status != "enabled" || (entry.menu != nil && !activeMenu(entry.menu, byID)) {
			continue
		}
		granted := assigned[key]
		if credentialPermission(key) {
			granted = generalAdmin && key == "entries.credential_view"
		}
		if result.owner || granted && containsPermissions(assigned, entry.requires) {
			result.keys[key] = true
		}
	}
	return result
}

type navigationMenu struct {
	domain.Menu
	Accessible bool `json:"accessible"`
}

type navigationModule struct {
	domain.Module
	Menus []navigationMenu `json:"menus"`
}

func SessionView(s *domain.State, a *Access) any {
	if a == nil {
		return map[string]any{"user": nil}
	}
	user := publicAdmin(a.user)
	roleNames := make([]string, 0, len(a.user.RoleIDs))
	for _, role := range s.Roles {
		if role.Status == "enabled" && slices.Contains(a.user.RoleIDs, role.ID) {
			roleNames = append(roleNames, role.Name)
		}
	}
	user["roleNames"] = roleNames

	keys := make([]string, 0, len(a.keys))
	for _, key := range permissionKeyOrder(s) {
		if a.keys[key] {
			keys = append(keys, key)
		}
	}

	navigation := make([]navigationModule, 0, len(s.Modules))
	byID := domain.MenusByID(s)
	collator := collate.New(language.SimplifiedChinese)
	compareOrder := func(leftSort int, leftName string, rightSort int, rightName string) int {
		if order := cmp.Compare(leftSort, rightSort); order != 0 {
			return order
		}
		return collator.CompareString(leftName, rightName)
	}
	for _, item := range s.Modules {
		if !a.keys[domain.ModuleKey(item)] {
			continue
		}
		var visible []navigationMenu
		seen := make(map[string]bool)
		for i := range s.Menus {
			entry := &s.Menus[i]
			if entry.ModuleID != item.ID || !a.keys[domain.MenuKey(*entry)] {
				continue
			}
			for parent := entry; parent != nil && !seen[parent.ID]; parent = parentMenu(parent, byID) {
				seen[parent.ID] = true
				visible = append(visible, navigationMenu{Menu: *parent, Accessible: a.keys[domain.MenuKey(*parent)]})
			}
		}
		if len(visible) == 0 {
			continue
		}
		slices.SortStableFunc(visible, func(left, right navigationMenu) int {
			return compareOrder(left.Sort, left.Name, right.Sort, right.Name)
		})
		navigation = append(navigation, navigationModule{Module: item, Menus: visible})
	}
	slices.SortStableFunc(navigation, func(left, right navigationModule) int {
		return compareOrder(left.Sort, left.Name, right.Sort, right.Name)
	})
	return map[string]any{"user": user, "permissionKeys": keys, "navigation": navigation}
}

func canManageRole(a *Access, item domain.Role) bool {
	// The implicit credential access is not in PermissionKeys.
	return !item.System && (a.owner || item.Code != GeneralAdminCode && containsPermissions(a.keys, item.PermissionKeys))
}

func canManageAdmin(s *domain.State, a *Access, item domain.Admin) bool {
	if item.System {
		return false
	}
	if a.owner {
		return true
	}
	for _, role := range s.Roles {
		if slices.Contains(item.RoleIDs, role.ID) && !canManageRole(a, role) {
			return false
		}
	}
	return true
}

var builtinResourceModules = map[string]string{
	"projects":     "module-projects",
	"services":     "module-projects",
	"entries":      "module-projects",
	"dictionaries": "module-iam",
}

func RequireKey(current *Access, key string) error {
	if !current.keys[key] {
		return &Error{Kind: Forbidden, Message: "你没有执行此操作的权限"}
	}
	return nil
}

func RequireResourceKey(data *domain.State, current *Access, resource, operation string) error {
	if resource == "dictionary-items" {
		resource, operation = "dictionaries", "item_"+operation
	}
	// Older stores may have a custom menu with the same code as a new built-in menu.
	if moduleID := builtinResourceModules[resource]; moduleID != "" && !HasBuiltinMenu(data, moduleID, resource) {
		if resource != "entries" || !HasBuiltinMenu(data, "module-workspace", resource) {
			return resourceForbidden("你没有执行此操作的权限")
		}
	}
	return RequireKey(current, resource+"."+operation)
}

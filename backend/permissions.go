package main

import (
	"cmp"
	"maps"
	"slices"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type access struct {
	user  admin
	owner bool
	keys  map[string]bool
}

type permission struct {
	module   module
	menu     *menu
	requires []string
	order    int
}

func moduleKey(item module) string {
	return item.Code + ".access"
}

func menuKey(item menu) string {
	return item.Code + ".read"
}

func hasBuiltinMenu(s *state, moduleID, code string) bool {
	return slices.ContainsFunc(s.Menus, func(item menu) bool {
		return item.System && item.ModuleID == moduleID && item.ID == "menu-"+code && item.Code == code
	})
}

func actionKey(item menu, code string) string {
	return item.Code + "." + code
}

func permissionCatalog(s *state) map[string]permission {
	catalog := make(map[string]permission, len(s.Modules)+len(s.Menus))
	modulesByID := make(map[string]module, len(s.Modules))
	for _, item := range s.Modules {
		modulesByID[item.ID] = item
		catalog[moduleKey(item)] = permission{module: item, order: len(catalog)}
	}
	for i := range s.Menus {
		item := &s.Menus[i]
		parentModule, exists := modulesByID[item.ModuleID]
		if !exists {
			continue
		}
		accessKey, readKey := moduleKey(parentModule), menuKey(*item)
		catalog[readKey] = permission{
			module: parentModule, menu: item, requires: []string{accessKey}, order: len(catalog),
		}
		for _, action := range item.Actions {
			catalog[actionKey(*item, action.Code)] = permission{
				module: parentModule, menu: item, requires: []string{accessKey, readKey}, order: len(catalog),
			}
		}
	}
	return catalog
}

func permissionKeyOrder(s *state) []string {
	catalog := permissionCatalog(s)
	keys := slices.AppendSeq(make([]string, 0, len(catalog)), maps.Keys(catalog))
	slices.SortFunc(keys, func(left, right string) int {
		return cmp.Compare(catalog[left].order, catalog[right].order)
	})
	return keys
}

func menusByID(s *state) map[string]*menu {
	byID := make(map[string]*menu, len(s.Menus))
	for i := range s.Menus {
		item := &s.Menus[i]
		byID[item.ID] = item
	}
	return byID
}

func parentMenu(item *menu, byID map[string]*menu) *menu {
	if item.ParentID == nil {
		return nil
	}
	return byID[*item.ParentID]
}

func activeMenu(item *menu, byID map[string]*menu) bool {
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

func ownerOnlyPermission(key string) bool {
	return key == "entries.credential_view" || key == "entries.credential_edit"
}

func accessFor(s *state, user admin) *access {
	result := &access{user: user, keys: make(map[string]bool)}
	assigned := make(map[string]bool)
	for _, role := range s.Roles {
		if role.Status != "enabled" || !slices.Contains(user.RoleIDs, role.ID) {
			continue
		}
		if role.ID == ownerRole {
			result.owner = true
		}
		for _, key := range role.PermissionKeys {
			assigned[key] = true
		}
	}
	byID := menusByID(s)
	for key, entry := range permissionCatalog(s) {
		if entry.module.Status != "enabled" || (entry.menu != nil && !activeMenu(entry.menu, byID)) {
			continue
		}
		if result.owner || !ownerOnlyPermission(key) && assigned[key] && containsPermissions(assigned, entry.requires) {
			result.keys[key] = true
		}
	}
	return result
}

type navigationMenu struct {
	menu
	Accessible bool `json:"accessible"`
}

type navigationModule struct {
	module
	Menus []navigationMenu `json:"menus"`
}

func sessionView(s *state, a *access) any {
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
	byID := menusByID(s)
	collator := collate.New(language.SimplifiedChinese)
	compareOrder := func(leftSort int, leftName string, rightSort int, rightName string) int {
		if order := cmp.Compare(leftSort, rightSort); order != 0 {
			return order
		}
		return collator.CompareString(leftName, rightName)
	}
	for _, item := range s.Modules {
		if !a.keys[moduleKey(item)] {
			continue
		}
		var visible []navigationMenu
		seen := make(map[string]bool)
		for i := range s.Menus {
			entry := &s.Menus[i]
			if entry.ModuleID != item.ID || !a.keys[menuKey(*entry)] {
				continue
			}
			for parent := entry; parent != nil && !seen[parent.ID]; parent = parentMenu(parent, byID) {
				seen[parent.ID] = true
				visible = append(visible, navigationMenu{menu: *parent, Accessible: a.keys[menuKey(*parent)]})
			}
		}
		if len(visible) == 0 {
			continue
		}
		slices.SortStableFunc(visible, func(left, right navigationMenu) int {
			return compareOrder(left.Sort, left.Name, right.Sort, right.Name)
		})
		navigation = append(navigation, navigationModule{module: item, Menus: visible})
	}
	slices.SortStableFunc(navigation, func(left, right navigationModule) int {
		return compareOrder(left.Sort, left.Name, right.Sort, right.Name)
	})
	return map[string]any{"user": user, "permissionKeys": keys, "navigation": navigation}
}

func canManageRole(a *access, item role) bool {
	return !item.System && (a.owner || containsPermissions(a.keys, item.PermissionKeys))
}

func canManageAdmin(s *state, a *access, item admin) bool {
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

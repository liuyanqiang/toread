package service

import (
	"slices"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

func publicAdmin(item domain.Admin) map[string]any {
	return map[string]any{
		"id": item.ID, "username": item.Username, "name": item.Name, "email": item.Email,
		"status": item.Status, "roleIds": item.RoleIDs, "lastLoginAt": item.LastLoginAt,
		"createdAt": item.CreatedAt, "system": item.System,
	}
}

func resourceSlice[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

func viewResource(s *domain.State, a *Access, item any) any {
	switch item := item.(type) {
	case domain.Admin:
		result := publicAdmin(item)
		result["manageable"] = canManageAdmin(s, a, item)
		return result
	case domain.Role:
		item.PermissionKeys = resourceSlice(item.PermissionKeys)
		if item.ID == domain.OwnerRole {
			item.PermissionKeys = permissionKeyOrder(s)
		}
		adminCount := 0
		for _, account := range s.Admins {
			if slices.Contains(account.RoleIDs, item.ID) {
				adminCount++
			}
		}
		return struct {
			domain.Role
			AdminCount int  `json:"adminCount"`
			Manageable bool `json:"manageable"`
		}{item, adminCount, canManageRole(a, item)}
	default:
		return item
	}
}

func ListResource(s *domain.State, a *Access, resource string) any {
	switch resource {
	case "admins":
		items := make([]any, 0, len(s.Admins))
		for _, item := range s.Admins {
			items = append(items, viewResource(s, a, item))
		}
		return items
	case "roles":
		items := make([]any, 0, len(s.Roles))
		for _, item := range s.Roles {
			items = append(items, viewResource(s, a, item))
		}
		return items
	case "modules":
		return resourceSlice(s.Modules)
	case "menus":
		return resourceSlice(s.Menus)
	case "projects", "services":
		return projectList(s, a)
	case "entries":
		return entryList(s)
	case "dictionaries":
		return listDictionaries(s)
	default:
		panic("unknown resource list")
	}
}

func OptionsFor(s *domain.State, a *Access) any {
	roles := []map[string]any{}
	if a.keys["admins.read"] {
		for _, item := range s.Roles {
			roles = append(roles, map[string]any{
				"id": item.ID, "name": item.Name, "code": item.Code, "status": item.Status,
				"system": item.System, "assignable": item.Status == "enabled" && canManageRole(a, item),
			})
		}
	}
	modules, menus := []domain.Module{}, []domain.Menu{}
	if a.keys["roles.read"] || a.keys["modules.read"] || a.keys["menus.read"] {
		modules, menus = resourceSlice(s.Modules), resourceSlice(s.Menus)
	}
	return map[string]any{"roles": roles, "modules": modules, "menus": menus}
}

func Dashboard(data *domain.State, current *Access) any {
	counts := make(map[string]int)
	for resource, count := range map[string]int{
		"admins": len(data.Admins), "roles": len(data.Roles),
		"modules": len(data.Modules), "menus": len(data.Menus),
	} {
		if current.keys[resource+".read"] {
			counts[resource] = count
		}
	}
	activities := []domain.AuditEntry{}
	if current.keys["audit.read"] {
		activities = data.Audit[:min(8, len(data.Audit))]
	}
	return map[string]any{"counts": counts, "activities": activities}
}

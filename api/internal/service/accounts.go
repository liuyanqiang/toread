package service

import (
	"fmt"
	"slices"
	"strings"

	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
)

func assignedRoleIDs(s *domain.State, a *Access, value any, previous []string) ([]string, error) {
	ids, err := resourceStringList(value, "角色列表")
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		index := slices.IndexFunc(s.Roles, func(item domain.Role) bool { return item.ID == id })
		if index < 0 {
			return nil, invalidResource("所选角色不存在")
		}
		target := s.Roles[index]
		if !canManageRole(a, target) {
			return nil, resourceForbidden("所选角色超出你的授权范围")
		}
		if !slices.Contains(previous, id) && target.Status != "enabled" {
			return nil, invalidResource("请选择已启用的角色")
		}
	}
	return ids, nil
}

func assignedPermissionKeys(s *domain.State, a *Access, value any) ([]string, error) {
	keys, err := resourceStringList(value, "权限列表")
	if err != nil {
		return nil, err
	}
	selected := make(map[string]bool, len(keys))
	for _, key := range keys {
		selected[key] = true
	}
	catalog := permissionCatalog(s)
	for _, key := range keys {
		if credentialPermission(key) {
			return nil, resourceForbidden("凭据权限由管理员角色决定，不能单独分配")
		}
		permission, exists := catalog[key]
		if !exists {
			return nil, invalidResource("权限不存在：" + key)
		}
		if !a.owner && !a.keys[key] {
			return nil, resourceForbidden("所选权限超出你的授权范围")
		}
		if !containsPermissions(selected, permission.requires) {
			return nil, invalidResource(fmt.Sprintf("请先授予 %s 关联的模块访问和菜单查看权限", key))
		}
	}
	return keys, nil
}

func updateAdminDetails(s *domain.State, a *Access, next domain.Admin, input map[string]any) (domain.Admin, error) {
	f := resourceForm{input: input}
	next.Username = strings.ToLower(f.text("username", next.Username, "登录账号", 40, true))
	if f.err == nil && !usernamePattern.MatchString(next.Username) {
		return next, invalidResource("登录账号需为 2 至 40 个字母、数字、点、下划线或短横线")
	}
	next.Name = f.text("name", next.Name, "姓名", 64, true)
	next.Email = strings.ToLower(f.text("email", next.Email, "邮箱", 254, false))
	if f.err != nil {
		return next, f.err
	}
	if next.Email != "" && !emailPattern.MatchString(next.Email) {
		return next, invalidResource("请输入有效的邮箱地址")
	}
	if err := uniqueResourceValue(s.Admins, next, "登录账号", func(item domain.Admin) string { return item.Username }); err != nil {
		return next, err
	}
	if err := uniqueResourceValue(s.Admins, next, "邮箱", func(item domain.Admin) string { return item.Email }); err != nil {
		return next, err
	}

	rawPassword := input["password"]
	if next.PasswordDigest != "" && (rawPassword == nil || rawPassword == "" || rawPassword == false || rawPassword == float64(0)) {
		return next, nil
	}
	if next.ID == a.user.ID {
		return next, resourceForbidden("请通过账号安全流程修改自己的密码")
	}
	password, ok := rawPassword.(string)
	if !ok || jsStringLength(password) < 8 || jsStringLength(password) > 128 {
		return next, invalidResource("密码需为 8 至 128 个字符")
	}
	digest, err := security.PasswordHash(password)
	next.PasswordDigest = digest
	return next, err
}

func updateRoleDetails(s *domain.State, next domain.Role, input map[string]any) (domain.Role, error) {
	previousCode := next.Code
	f := resourceForm{input: input}
	next.Name = f.text("name", next.Name, "角色名称", 64, true)
	next.Code = f.code("code", next.Code, "角色标识")
	next.Description = f.text("description", next.Description, "描述", 255, false)
	if f.err != nil {
		return next, f.err
	}
	if previousCode != "" && previousCode != next.Code {
		return next, invalidResource("已创建的角色标识不能修改")
	}
	if err := uniqueResourceValue(s.Roles, next, "角色名称", func(item domain.Role) string { return item.Name }); err != nil {
		return next, err
	}
	return next, uniqueResourceValue(s.Roles, next, "角色标识", func(item domain.Role) string { return item.Code })
}

func (m resourceMutation) admin(next domain.Admin) (domain.Admin, error) {
	var err error
	switch m.operation {
	case "create":
		next.ID, next.CreatedAt = newID(), timestamp()
		next.Status, err = parseResourceStatus(fieldOr(m.input, "status", "enabled"))
		if err != nil {
			return next, err
		}
		next.RoleIDs, err = assignedRoleIDs(m.state, m.access, fieldOr(m.input, "roleIds", []any{}), nil)
		if err != nil {
			return next, err
		}
		if len(next.RoleIDs) > 0 && !m.access.keys["admins.assign"] {
			return next, resourceForbidden("你没有分配角色的权限")
		}
	case "toggle":
		next.Status, err = parseResourceStatus(m.input["status"])
		return next, err
	case "assign":
		next.RoleIDs, err = assignedRoleIDs(m.state, m.access, m.input["roleIds"], next.RoleIDs)
		return next, err
	}
	return updateAdminDetails(m.state, m.access, next, m.input)
}

func (m resourceMutation) role(next domain.Role) (domain.Role, error) {
	var err error
	switch m.operation {
	case "create":
		next.ID = newID()
		next.Status, err = parseResourceStatus(fieldOr(m.input, "status", "enabled"))
		if err != nil {
			return next, err
		}
		next.PermissionKeys, err = assignedPermissionKeys(m.state, m.access, fieldOr(m.input, "permissionKeys", []any{}))
		if err != nil {
			return next, err
		}
		if len(next.PermissionKeys) > 0 && !m.access.keys["roles.grant"] {
			return next, resourceForbidden("你没有配置角色权限的权限")
		}
	case "toggle":
		next.Status, err = parseResourceStatus(m.input["status"])
		return next, err
	case "grant":
		next.PermissionKeys, err = assignedPermissionKeys(m.state, m.access, m.input["permissionKeys"])
		return next, err
	}
	next, err = updateRoleDetails(m.state, next, m.input)
	if err == nil && next.Code == GeneralAdminCode && !m.access.owner {
		return next, resourceForbidden("仅超级管理员可管理该管理员角色")
	}
	return next, err
}

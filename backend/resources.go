package main

import (
	"fmt"
	"math"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

var resourceNames = map[string]string{
	"admins": "管理员", "roles": "角色", "modules": "模块", "menus": "菜单",
	"projects": "项目", "services": "服务",
	"entries": "项目资源", "dictionaries": "字典类型", "dictionary-items": "字典项",
}

var (
	resourceCodePattern = regexp.MustCompile("^[a-z][a-z0-9_-]{1,47}$")
	usernamePattern     = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{1,39}$")
	emailPattern        = regexp.MustCompile(`^[^@\s]+@[^@\s.]+(?:\.[^@\s.]+)+$`)
	menuPathPattern     = regexp.MustCompile(`^/[a-zA-Z0-9_-]+(?:/[a-zA-Z0-9_-]+)*$`)
	reservedPathPattern = regexp.MustCompile(`(?i)^/(api|assets|login)(/|$)`)
)

func invalidResource(message string) error {
	return &apiError{status: http.StatusBadRequest, message: message}
}

func resourceConflict(message string) error {
	return &apiError{status: http.StatusConflict, message: message}
}

func resourceForbidden(message string) error {
	return &apiError{status: http.StatusForbidden, message: message}
}

func fieldOr(input map[string]any, key string, fallback any) any {
	if value := input[key]; value != nil {
		return value
	}
	return fallback
}

func resourceString(value any, label string, max int, required bool) (string, error) {
	raw, ok := value.(string)
	trimmed := strings.TrimSpace(raw)
	if !ok || jsStringLength(raw) > max || required && trimmed == "" {
		limit := fmt.Sprintf("最多 %d 个字符", max)
		if required {
			limit = "不能为空且" + limit
		}
		return "", invalidResource(label + limit)
	}
	return trimmed, nil
}

type resourceForm struct {
	input map[string]any
	err   error
}

func (f *resourceForm) text(key string, fallback any, label string, max int, required bool) string {
	if f.err != nil {
		return ""
	}
	value, err := resourceString(fieldOr(f.input, key, fallback), label, max, required)
	f.err = err
	return value
}

func (f *resourceForm) code(key, fallback, label string) string {
	value := f.text(key, fallback, label, 48, true)
	if f.err == nil && !resourceCodePattern.MatchString(value) {
		f.err = invalidResource(label + "需以小写字母开头，由 2 至 48 个小写字母、数字、下划线或短横线组成")
	}
	return value
}

func (f *resourceForm) sort(fallback int) int {
	if f.err != nil {
		return 0
	}
	value, ok := fieldOr(f.input, "sort", float64(fallback)).(float64)
	if !ok || math.Trunc(value) != value || value < 0 || value > 65535 {
		f.err = invalidResource("排序需为 0 至 65535 的整数")
	}
	return int(value)
}

func parseResourceStatus(value any) (string, error) {
	status, ok := value.(string)
	if !ok || status != "enabled" && status != "disabled" {
		return "", invalidResource("状态应为启用或停用")
	}
	return status, nil
}

func resourceStringList(value any, label string) ([]string, error) {
	raw, ok := value.([]any)
	if !ok {
		return nil, invalidResource(label + "格式错误")
	}
	items := make([]string, 0, len(raw))
	for _, item := range raw {
		text, ok := item.(string)
		if !ok || text == "" {
			return nil, invalidResource(label + "格式错误")
		}
		items = append(items, text)
	}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if seen[item] {
			return nil, invalidResource(label + "包含重复项")
		}
		seen[item] = true
	}
	return items, nil
}

func assignedRoleIDs(s *state, a *access, value any, previous []string) ([]string, error) {
	ids, err := resourceStringList(value, "角色列表")
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		index := slices.IndexFunc(s.Roles, func(item role) bool { return item.ID == id })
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

func assignedPermissionKeys(s *state, a *access, value any) ([]string, error) {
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
		if ownerOnlyPermission(key) {
			return nil, resourceForbidden("资源凭据仅限超级管理员，无法授权给其他角色")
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

type resourceRecord interface {
	admin | role | module | menu | project | service | entry | dictionary | dictionaryItem
}

type resourceInfo struct {
	id, name, status string
	system           bool
}

func recordInfo(item any) resourceInfo {
	switch item := item.(type) {
	case admin:
		return resourceInfo{item.ID, item.Name, item.Status, item.System}
	case role:
		return resourceInfo{item.ID, item.Name, item.Status, item.System}
	case module:
		return resourceInfo{item.ID, item.Name, item.Status, item.System}
	case menu:
		return resourceInfo{item.ID, item.Name, item.Status, item.System}
	case project:
		return resourceInfo{item.ID, item.Name, item.Status, false}
	case service:
		return resourceInfo{item.ID, item.Name, item.Status, false}
	case entry:
		return resourceInfo{item.ID, item.Name, item.Status, false}
	case dictionary:
		return resourceInfo{item.ID, item.Name, item.Status, false}
	case dictionaryItem:
		return resourceInfo{item.ID, item.Name, item.Status, false}
	default:
		panic("unknown record type")
	}
}

func uniqueResourceValue[T resourceRecord](items []T, item T, label string, getValue func(T) string) error {
	value := getValue(item)
	id := recordInfo(item).id
	if value != "" && slices.ContainsFunc(items, func(other T) bool {
		return recordInfo(other).id != id && getValue(other) == value
	}) {
		return resourceConflict(label + "已存在")
	}
	return nil
}

func updateAdminDetails(s *state, a *access, next admin, input map[string]any) (admin, error) {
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
	if err := uniqueResourceValue(s.Admins, next, "登录账号", func(item admin) string { return item.Username }); err != nil {
		return next, err
	}
	if err := uniqueResourceValue(s.Admins, next, "邮箱", func(item admin) string { return item.Email }); err != nil {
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
	digest, err := passwordHash(password)
	next.PasswordDigest = digest
	return next, err
}

func updateRoleDetails(s *state, next role, input map[string]any) (role, error) {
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
	if err := uniqueResourceValue(s.Roles, next, "角色名称", func(item role) string { return item.Name }); err != nil {
		return next, err
	}
	return next, uniqueResourceValue(s.Roles, next, "角色标识", func(item role) string { return item.Code })
}

func updateModuleDetails(s *state, next module, input map[string]any) (module, error) {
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
	if err := uniqueResourceValue(s.Modules, next, "模块名称", func(item module) string { return item.Name }); err != nil {
		return next, err
	}
	return next, uniqueResourceValue(s.Modules, next, "模块标识", func(item module) string { return item.Code })
}

func parseMenuActions(value any) ([]menuAction, error) {
	list, ok := value.([]any)
	if !ok || len(list) > 40 {
		return nil, invalidResource("一个菜单最多可以配置 40 个操作")
	}
	actions := make([]menuAction, 0, len(list))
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
		actions = append(actions, menuAction{Code: code, Name: name})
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

func checkMenuParents(s *state, next menu) error {
	seen := map[string]bool{next.ID: true}
	for id := next.ParentID; id != nil; {
		index := slices.IndexFunc(s.Menus, func(item menu) bool { return item.ID == *id })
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

func hasResourceGrants(s *state, keys []string) bool {
	for _, item := range s.Roles {
		for _, key := range item.PermissionKeys {
			if slices.Contains(keys, key) {
				return true
			}
		}
	}
	return false
}

func menuGrantKeys(item menu) []string {
	keys := make([]string, 0, len(item.Actions)+1)
	keys = append(keys, menuKey(item))
	for _, action := range item.Actions {
		keys = append(keys, actionKey(item, action.Code))
	}
	return keys
}

func checkMenuUpdate(s *state, old, next menu) error {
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
		if slices.ContainsFunc(s.Menus, func(item menu) bool { return sameParent(item.ParentID, &old.ID) }) {
			return resourceConflict("请先迁移该菜单下的子菜单")
		}
		if hasResourceGrants(s, menuGrantKeys(old)) {
			return resourceConflict("请先从角色中移除该菜单的授权，再变更所属模块")
		}
	}
	return nil
}

func updateMenuDetails(s *state, old menu, input map[string]any) (menu, error) {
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
	if !slices.ContainsFunc(s.Modules, func(item module) bool { return item.ID == next.ModuleID }) {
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
	if err := uniqueResourceValue(s.Menus, next, "菜单标识", func(item menu) string { return item.Code }); err != nil {
		return next, err
	}
	if next.Path != "" && slices.ContainsFunc(s.Menus, func(item menu) bool {
		return item.ID != next.ID && strings.EqualFold(item.Path, next.Path)
	}) {
		return next, resourceConflict("菜单路由已存在")
	}
	if slices.ContainsFunc(s.Menus, func(item menu) bool {
		return item.ID != next.ID && item.ModuleID == next.ModuleID && sameParent(item.ParentID, next.ParentID) && item.Name == next.Name
	}) {
		return next, resourceConflict("同级菜单已使用该名称")
	}
	return next, nil
}

func recordAudit(s *state, actor admin, action, resource, target, detail string) {
	s.Audit = slices.Insert(s.Audit, 0, auditEntry{
		ID: newID(), Actor: actor.Name, Action: action, Resource: resource,
		Target: target, Detail: detail, CreatedAt: timestamp(),
	})
}

func resourceSlice[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

func viewResource(s *state, a *access, item any) any {
	switch item := item.(type) {
	case admin:
		result := publicAdmin(item)
		result["manageable"] = canManageAdmin(s, a, item)
		return result
	case role:
		item.PermissionKeys = resourceSlice(item.PermissionKeys)
		if item.ID == ownerRole {
			item.PermissionKeys = permissionKeyOrder(s)
		}
		adminCount := 0
		for _, account := range s.Admins {
			if slices.Contains(account.RoleIDs, item.ID) {
				adminCount++
			}
		}
		return struct {
			role
			AdminCount int  `json:"adminCount"`
			Manageable bool `json:"manageable"`
		}{item, adminCount, canManageRole(a, item)}
	default:
		return item
	}
}

func listResource(s *state, a *access, resource string) any {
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

func optionsFor(s *state, a *access) any {
	roles := []map[string]any{}
	if a.keys["admins.read"] {
		for _, item := range s.Roles {
			roles = append(roles, map[string]any{
				"id": item.ID, "name": item.Name, "code": item.Code, "status": item.Status,
				"system": item.System, "assignable": item.Status == "enabled" && canManageRole(a, item),
			})
		}
	}
	modules, menus := []module{}, []menu{}
	if a.keys["roles.read"] || a.keys["modules.read"] || a.keys["menus.read"] {
		modules, menus = resourceSlice(s.Modules), resourceSlice(s.Menus)
	}
	return map[string]any{"roles": roles, "modules": modules, "menus": menus}
}

type resourceMutation struct {
	state                   *state
	access                  *access
	resource, operation, id string
	input                   map[string]any
}

func (m resourceMutation) mutationStatus(previous string) (string, error) {
	switch m.operation {
	case "create":
		return parseResourceStatus(fieldOr(m.input, "status", "enabled"))
	case "toggle":
		return parseResourceStatus(m.input["status"])
	default:
		if status, present := m.input["status"]; present && status != previous {
			return "", invalidResource("请使用启用与停用操作修改状态")
		}
		return previous, nil
	}
}

func (m resourceMutation) checkTarget(item any) error {
	switch item := item.(type) {
	case admin:
		if item.ID == m.access.user.ID && m.operation != "update" {
			return resourceForbidden("不能更改自己的角色、停用或删除自己的账号")
		}
		if !canManageAdmin(m.state, m.access, item) {
			return resourceForbidden("该管理员账号超出你的管理范围")
		}
	case role:
		if !canManageRole(m.access, item) {
			return resourceForbidden("该角色超出你的管理范围")
		}
	}
	if recordInfo(item).system && m.operation != "update" {
		return resourceForbidden("系统内置记录不能停用或删除")
	}
	return nil
}

func (m resourceMutation) checkDelete(item any) error {
	switch item := item.(type) {
	case role:
		if slices.ContainsFunc(m.state.Admins, func(account admin) bool { return slices.Contains(account.RoleIDs, item.ID) }) {
			return resourceConflict("还有管理员使用该角色，请先取消分配")
		}
	case module:
		if slices.ContainsFunc(m.state.Menus, func(entry menu) bool { return entry.ModuleID == item.ID }) {
			return resourceConflict("模块下还有菜单，请先迁移或删除关联菜单")
		}
		if hasResourceGrants(m.state, []string{moduleKey(item)}) {
			return resourceConflict("请先从角色中移除该模块的授权")
		}
	case menu:
		if slices.ContainsFunc(m.state.Menus, func(entry menu) bool { return sameParent(entry.ParentID, &item.ID) }) {
			return resourceConflict("还有子菜单，请先迁移或删除子菜单")
		}
		if hasResourceGrants(m.state, menuGrantKeys(item)) {
			return resourceConflict("请先从角色中移除该菜单的授权")
		}
	case project:
		if slices.ContainsFunc(m.state.Services, func(v service) bool { return v.ProjectID == item.ID }) ||
			slices.ContainsFunc(m.state.Entries, func(e entry) bool { return e.ProjectID == item.ID }) {
			return resourceConflict("项目下还有服务或资源，请先处理关联记录")
		}
	case service:
		if slices.ContainsFunc(m.state.Entries, func(e entry) bool { return e.ServiceID == item.ID }) {
			return resourceConflict("服务下还有资源，请先迁移或删除关联资源")
		}
	case entry:
		if item.CredentialCiphertext != "" {
			return resourceConflict("请先清除已保存的凭据，再删除资源")
		}
	case dictionary:
		if isEntryDictionary(item.Code) {
			return resourceConflict("项目资源依赖该字典类型，如不再使用请改为停用")
		}
		if slices.ContainsFunc(m.state.DictionaryItems, func(child dictionaryItem) bool { return child.DictionaryID == item.ID }) {
			return resourceConflict("该字典类型下还有字典项，请先删除字典项")
		}
	case dictionaryItem:
		if isEntryOptionUsed(m.state, item) {
			return resourceConflict("项目资源正在使用该字典项，请先调整关联资源或改为停用")
		}
	}
	return nil
}

func (m resourceMutation) admin(next admin) (admin, error) {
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

func (m resourceMutation) role(next role) (role, error) {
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
	return updateRoleDetails(m.state, next, m.input)
}

func (m resourceMutation) module(next module) (module, error) {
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

func (m resourceMutation) menu(next menu) (menu, error) {
	var err error
	switch m.operation {
	case "create":
		next.ID, next.Icon, next.Sort, next.Actions = newID(), "menu", 100, []menuAction{}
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

func (m resourceMutation) audit(action, target, detail string) {
	recordAudit(m.state, m.access.user, action, resourceNames[m.resource], target, detail)
}

func (m resourceMutation) auditChange(item any) {
	info := recordInfo(item)
	name := resourceNames[m.resource]
	switch m.operation {
	case "toggle":
		action := "停用"
		if info.status == "enabled" {
			action = "启用"
		}
		m.audit(action, info.name, action+name)
	case "assign":
		m.audit("分配角色", info.name, fmt.Sprintf("已分配 %d 个角色", len(item.(admin).RoleIDs)))
	case "grant":
		m.audit("配置权限", info.name, fmt.Sprintf("已配置 %d 项权限", len(item.(role).PermissionKeys)))
	default:
		m.audit("编辑", info.name, "更新"+name+"资料")
	}
}

func mutateCollection[T resourceRecord](m resourceMutation, records *[]T, build func(T) (T, error)) (any, error) {
	if m.operation == "create" {
		var zero T
		item, err := build(zero)
		if err != nil {
			return nil, err
		}
		*records = slices.Insert(*records, 0, item)
		m.audit("新建", recordInfo(item).name, "新建"+resourceNames[m.resource])
		return viewResource(m.state, m.access, item), nil
	}

	index := slices.IndexFunc(*records, func(item T) bool { return recordInfo(item).id == m.id })
	if index < 0 {
		return nil, &apiError{status: http.StatusNotFound, message: resourceNames[m.resource] + "不存在"}
	}
	old := (*records)[index]
	if err := m.checkTarget(old); err != nil {
		return nil, err
	}
	if m.operation == "delete" {
		if err := m.checkDelete(old); err != nil {
			return nil, err
		}
		*records = slices.Delete(*records, index, index+1)
		m.audit("删除", recordInfo(old).name, "删除"+resourceNames[m.resource])
		return nil, nil
	}

	next, err := build(old)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(next, old) {
		(*records)[index] = next
		m.auditChange(next)
	}
	return viewResource(m.state, m.access, next), nil
}

func mutateResource(s *state, a *access, resource, operation, id string, input map[string]any) (any, error) {
	mutation := resourceMutation{state: s, access: a, resource: resource, operation: operation, id: id, input: input}
	switch resource {
	case "admins":
		return mutateCollection(mutation, &s.Admins, mutation.admin)
	case "roles":
		return mutateCollection(mutation, &s.Roles, mutation.role)
	case "modules":
		return mutateCollection(mutation, &s.Modules, mutation.module)
	case "menus":
		return mutateCollection(mutation, &s.Menus, mutation.menu)
	case "projects":
		return mutateCollection(mutation, &s.Projects, mutation.project)
	case "services":
		return mutateCollection(mutation, &s.Services, mutation.service)
	case "entries":
		return mutateCollection(mutation, &s.Entries, mutation.entry)
	case "dictionaries":
		return mutateCollection(mutation, &s.Dictionaries, mutation.dictionary)
	case "dictionary-items":
		return mutateCollection(mutation, &s.DictionaryItems, mutation.dictionaryItem)
	default:
		return nil, &apiError{status: http.StatusNotFound, message: "接口不存在"}
	}
}

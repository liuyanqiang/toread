package service

import (
	"crypto/rand"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/liuyanqiang/toread/api/internal/domain"
)

var resourceNames = map[string]string{
	"admins": "管理员", "roles": "角色", "modules": "模块", "menus": "菜单",
	"projects": "项目", "services": "服务",
	"entries": "项目资源", "dictionaries": "字典类型", "dictionary-items": "字典项",
}

func newID() string {
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

func timestamp() string {
	return domain.StoredTime(time.Now())
}

type resourceRecord interface {
	domain.Admin | domain.Role | domain.Module | domain.Menu | domain.Project | domain.Service | domain.Entry | domain.Dictionary | domain.DictionaryItem
}

type resourceInfo struct {
	id, name, status string
	system           bool
}

func recordInfo(item any) resourceInfo {
	switch item := item.(type) {
	case domain.Admin:
		return resourceInfo{item.ID, item.Name, item.Status, item.System}
	case domain.Role:
		return resourceInfo{item.ID, item.Name, item.Status, item.System}
	case domain.Module:
		return resourceInfo{item.ID, item.Name, item.Status, item.System}
	case domain.Menu:
		return resourceInfo{item.ID, item.Name, item.Status, item.System}
	case domain.Project:
		return resourceInfo{item.ID, item.Name, item.Status, false}
	case domain.Service:
		return resourceInfo{item.ID, item.Name, item.Status, false}
	case domain.Entry:
		return resourceInfo{item.ID, item.Name, item.Status, false}
	case domain.Dictionary:
		return resourceInfo{item.ID, item.Name, item.Status, false}
	case domain.DictionaryItem:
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

func recordAudit(s *domain.State, actor domain.Admin, action, resource, target, detail string) {
	s.Audit = slices.Insert(s.Audit, 0, domain.AuditEntry{
		ID: newID(), Actor: actor.Name, Action: action, Resource: resource,
		Target: target, Detail: detail, CreatedAt: timestamp(),
	})
}

type resourceMutation struct {
	state                   *domain.State
	access                  *Access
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
	case domain.Admin:
		if item.ID == m.access.user.ID && m.operation != "update" {
			return resourceForbidden("不能更改自己的角色、停用或删除自己的账号")
		}
		if !canManageAdmin(m.state, m.access, item) {
			return resourceForbidden("该管理员账号超出你的管理范围")
		}
	case domain.Role:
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
	case domain.Role:
		if slices.ContainsFunc(m.state.Admins, func(account domain.Admin) bool { return slices.Contains(account.RoleIDs, item.ID) }) {
			return resourceConflict("还有管理员使用该角色，请先取消分配")
		}
	case domain.Module:
		if slices.ContainsFunc(m.state.Menus, func(entry domain.Menu) bool { return entry.ModuleID == item.ID }) {
			return resourceConflict("模块下还有菜单，请先迁移或删除关联菜单")
		}
		if hasResourceGrants(m.state, []string{domain.ModuleKey(item)}) {
			return resourceConflict("请先从角色中移除该模块的授权")
		}
	case domain.Menu:
		if slices.ContainsFunc(m.state.Menus, func(entry domain.Menu) bool { return sameParent(entry.ParentID, &item.ID) }) {
			return resourceConflict("还有子菜单，请先迁移或删除子菜单")
		}
		if hasResourceGrants(m.state, menuGrantKeys(item)) {
			return resourceConflict("请先从角色中移除该菜单的授权")
		}
	case domain.Project:
		if slices.ContainsFunc(m.state.Services, func(v domain.Service) bool { return v.ProjectID == item.ID }) ||
			slices.ContainsFunc(m.state.Entries, func(e domain.Entry) bool { return e.ProjectID == item.ID }) {
			return resourceConflict("项目下还有服务或资源，请先处理关联记录")
		}
	case domain.Service:
		if slices.ContainsFunc(m.state.Entries, func(e domain.Entry) bool { return e.ServiceID == item.ID }) {
			return resourceConflict("服务下还有资源，请先迁移或删除关联资源")
		}
	case domain.Entry:
		if item.CredentialCiphertext != "" {
			return resourceConflict("请先清除已保存的凭据，再删除资源")
		}
	case domain.Dictionary:
		if isEntryDictionary(item.Code) {
			return resourceConflict("项目资源依赖该字典类型，如不再使用请改为停用")
		}
		if slices.ContainsFunc(m.state.DictionaryItems, func(child domain.DictionaryItem) bool { return child.DictionaryID == item.ID }) {
			return resourceConflict("该字典类型下还有字典项，请先删除字典项")
		}
	case domain.DictionaryItem:
		if isEntryOptionUsed(m.state, item) {
			return resourceConflict("项目资源正在使用该字典项，请先调整关联资源或改为停用")
		}
	}
	return nil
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
		m.audit("分配角色", info.name, fmt.Sprintf("已分配 %d 个角色", len(item.(domain.Admin).RoleIDs)))
	case "grant":
		m.audit("配置权限", info.name, fmt.Sprintf("已配置 %d 项权限", len(item.(domain.Role).PermissionKeys)))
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
		return nil, &Error{Kind: NotFound, Message: resourceNames[m.resource] + "不存在"}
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

func MutateResource(s *domain.State, a *Access, resource, operation, id string, input map[string]any) (any, error) {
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
		return nil, &Error{Kind: NotFound, Message: "接口不存在"}
	}
}

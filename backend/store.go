package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/scrypt"
)

const ownerRole = "role-owner"

type state struct {
	Admins  []admin      `json:"admins"`
	Roles   []role       `json:"roles"`
	Modules []module     `json:"modules"`
	Menus   []menu       `json:"menus"`
	Audit   []auditEntry `json:"audit"`
}

type admin struct {
	ID             string   `json:"id"`
	Username       string   `json:"username"`
	Name           string   `json:"name"`
	Email          string   `json:"email"`
	Status         string   `json:"status"`
	RoleIDs        []string `json:"roleIds"`
	LastLoginAt    *string  `json:"lastLoginAt"`
	CreatedAt      string   `json:"createdAt"`
	System         bool     `json:"system"`
	PasswordDigest string   `json:"passwordDigest"`
}

type role struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Code           string   `json:"code"`
	Description    string   `json:"description"`
	PermissionKeys []string `json:"permissionKeys"`
	Status         string   `json:"status"`
	System         bool     `json:"system"`
}

type module struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Sort        int    `json:"sort"`
	Status      string `json:"status"`
	System      bool   `json:"system"`
}

type menu struct {
	ID       string       `json:"id"`
	ModuleID string       `json:"moduleId"`
	ParentID *string      `json:"parentId"`
	Name     string       `json:"name"`
	Code     string       `json:"code"`
	Path     string       `json:"path"`
	Icon     string       `json:"icon"`
	Sort     int          `json:"sort"`
	Status   string       `json:"status"`
	System   bool         `json:"system"`
	Actions  []menuAction `json:"actions"`
}

type menuAction struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type auditEntry struct {
	ID        string `json:"id"`
	Actor     string `json:"actor"`
	Action    string `json:"action"`
	Resource  string `json:"resource"`
	Target    string `json:"target"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"createdAt"`
}

func publicAdmin(item admin) map[string]any {
	return map[string]any{
		"id": item.ID, "username": item.Username, "name": item.Name, "email": item.Email,
		"status": item.Status, "roleIds": item.RoleIDs, "lastLoginAt": item.LastLoginAt,
		"createdAt": item.CreatedAt, "system": item.System,
	}
}

func newID() string {
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}

func timestamp() string {
	return storedTime(time.Now())
}

func storedTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func passwordHash(password string) (string, error) {
	var rawSalt [16]byte
	rand.Read(rawSalt[:])
	salt := hex.EncodeToString(rawSalt[:])
	key, err := derivePassword(password, salt)
	if err != nil {
		return "", err
	}
	return salt + ":" + hex.EncodeToString(key), nil
}

func derivePassword(password, salt string) ([]byte, error) {
	// The original store uses the hex salt text as the scrypt input.
	return scrypt.Key([]byte(password), []byte(salt), 16384, 8, 1, 64)
}

func checkPassword(password, digest string) bool {
	salt, hash, found := strings.Cut(digest, ":")
	if !found || len(salt) != 32 || len(hash) != 128 {
		return false
	}
	expected, err := hex.DecodeString(hash)
	if err != nil {
		return false
	}
	key, err := derivePassword(password, salt)
	return err == nil && subtle.ConstantTimeCompare(key, expected) == 1
}

type store struct {
	file string
	data *state
}

// The HTTP service serializes all reads and transactions for this store.
func openStore(file string) (*store, error) {
	raw, err := os.ReadFile(file)
	if err == nil {
		var existing state
		if err := json.Unmarshal(raw, &existing); err != nil {
			return nil, fmt.Errorf("decode mock data: %w", err)
		}
		if existing.Admins == nil || existing.Roles == nil || existing.Modules == nil || existing.Menus == nil || existing.Audit == nil {
			return nil, errors.New("invalid mock data: expected admins, roles, modules, menus and audit arrays")
		}
		return &store{file: file, data: &existing}, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read mock data: %w", err)
	}
	initial, err := seedState()
	if err != nil {
		return nil, fmt.Errorf("seed mock data: %w", err)
	}
	s := &store{file: file, data: initial}
	if err := s.save(initial); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *store) transact(update func(*state) error) error {
	next := s.data.clone()
	if err := update(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.data = next
	return nil
}

func (s *state) clone() *state {
	next := &state{
		Admins: slices.Clone(s.Admins), Roles: slices.Clone(s.Roles),
		Modules: slices.Clone(s.Modules), Menus: slices.Clone(s.Menus), Audit: slices.Clone(s.Audit),
	}
	for i := range next.Admins {
		next.Admins[i].RoleIDs = slices.Clone(next.Admins[i].RoleIDs)
		next.Admins[i].LastLoginAt = cloneStringPointer(next.Admins[i].LastLoginAt)
	}
	for i := range next.Roles {
		next.Roles[i].PermissionKeys = slices.Clone(next.Roles[i].PermissionKeys)
	}
	for i := range next.Menus {
		next.Menus[i].Actions = slices.Clone(next.Menus[i].Actions)
		next.Menus[i].ParentID = cloneStringPointer(next.Menus[i].ParentID)
	}
	return next
}

func cloneStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func (s *store) save(data *state) error {
	dir := filepath.Dir(s.file)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create mock data directory: %w", err)
	}
	file, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary mock data file: %w", err)
	}
	defer os.Remove(file.Name())
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(data); err != nil {
		return fmt.Errorf("encode mock data: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync mock data: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close mock data: %w", err)
	}
	if err := os.Rename(file.Name(), s.file); err != nil {
		return fmt.Errorf("replace mock data: %w", err)
	}
	return nil
}

func seedState() (*state, error) {
	modules := []module{
		{ID: "module-workspace", Name: "工作台", Code: "workspace", Description: "查看系统概览与近期动态", Icon: "dashboard", Sort: 10},
		{ID: "module-iam", Name: "权限管理", Code: "iam", Description: "管理后台账号、角色与授权资源", Icon: "safety", Sort: 20},
		{ID: "module-governance", Name: "系统治理", Code: "governance", Description: "查看后台操作与权限变更记录", Icon: "audit", Sort: 30},
	}
	for i := range modules {
		modules[i].Status = "enabled"
		modules[i].System = true
	}

	lifecycle := []menuAction{{"create", "新建"}, {"update", "编辑"}, {"toggle", "启用与停用"}, {"delete", "删除"}}
	menus := []menu{
		{ModuleID: "module-workspace", Name: "概览", Code: "dashboard", Icon: "dashboard", Sort: 10, Actions: []menuAction{}},
		{ModuleID: "module-iam", Name: "管理员", Code: "admins", Icon: "team", Sort: 10, Actions: slices.Insert(slices.Clone(lifecycle), 2, menuAction{"assign", "分配角色"})},
		{ModuleID: "module-iam", Name: "角色管理", Code: "roles", Icon: "safety", Sort: 20, Actions: slices.Insert(slices.Clone(lifecycle), 2, menuAction{"grant", "配置权限"})},
		{ModuleID: "module-iam", Name: "模块管理", Code: "modules", Icon: "app", Sort: 30, Actions: slices.Clone(lifecycle)},
		{ModuleID: "module-iam", Name: "菜单管理", Code: "menus", Icon: "menu", Sort: 40, Actions: slices.Clone(lifecycle)},
		{ModuleID: "module-governance", Name: "操作日志", Code: "audit", Icon: "audit", Sort: 10, Actions: []menuAction{}},
	}
	for i := range menus {
		entry := &menus[i]
		entry.ID = "menu-" + entry.Code
		entry.Path = "/" + entry.Code
		entry.Status = "enabled"
		entry.System = true
	}

	overview := []string{"workspace.access", "dashboard.read"}
	roles := []role{
		{ID: ownerRole, Name: "超级管理员", Code: "super_admin", Description: "拥有系统全部权限，负责管理后台", PermissionKeys: []string{}, Status: "enabled", System: true},
		{ID: "role-ops", Name: "运营管理员", Code: "operations", Description: "查看工作台，创建和编辑权限范围内的账号", PermissionKeys: append(slices.Clone(overview), "iam.access", "admins.read", "admins.create", "admins.update"), Status: "enabled"},
		{ID: "role-audit", Name: "审计员", Code: "auditor", Description: "查看系统概览和后台操作日志", PermissionKeys: append(slices.Clone(overview), "governance.access", "audit.read"), Status: "enabled"},
		{ID: "role-support", Name: "客服管理员", Code: "support", Description: "查看工作台和管理员列表", PermissionKeys: append(slices.Clone(overview), "iam.access", "admins.read"), Status: "enabled"},
		{ID: "role-temp", Name: "临时协作", Code: "temporary", Description: "给短期协作账号分配工作台查看权限", PermissionKeys: overview, Status: "disabled"},
	}

	now := time.Now()
	ago := func(hours float64) string { return storedTime(now.Add(-time.Duration(hours * float64(time.Hour)))) }
	accounts := []struct {
		username, name, mailbox, roleID, status string
		lastSeen                                float64
	}{
		{"admin", "陈予安", "admin", ownerRole, "enabled", 0.1},
		{"ops", "林知遥", "operations", "role-ops", "enabled", 2.5},
		{"auditor", "周谨", "audit", "role-audit", "enabled", 25},
		{"xiaoyu", "梁雨桐", "xiaoyu", "role-support", "enabled", 29},
		{"ming", "顾明川", "ming", "role-ops", "enabled", 50},
		{"shulan", "沈舒兰", "shulan", "role-support", "disabled", 165},
		{"jun", "陆俊", "jun", "role-temp", "disabled", 195},
		{"yue", "许清越", "yue", "", "enabled", 0},
	}
	admins := make([]admin, 0, len(accounts))
	for index, account := range accounts {
		digest, err := passwordHash("Demo1234!")
		if err != nil {
			return nil, err
		}
		entry := admin{
			ID: "admin-" + account.username, Username: account.username, Name: account.name,
			Email: account.mailbox + "@example.com", Status: account.status, RoleIDs: []string{},
			CreatedAt: ago(float64(900 - index*84)), System: account.roleID == ownerRole, PasswordDigest: digest,
		}
		if account.roleID != "" {
			entry.RoleIDs = append(entry.RoleIDs, account.roleID)
		}
		if account.lastSeen != 0 {
			lastLogin := ago(account.lastSeen)
			entry.LastLoginAt = &lastLogin
		}
		admins = append(admins, entry)
	}

	audit := []auditEntry{
		{ID: "audit-demo-0", Actor: "陈予安", Action: "新建", Resource: "管理员", Target: "许清越", Detail: "账号已创建，待分配角色", CreatedAt: ago(1.4)},
		{ID: "audit-demo-1", Actor: "林知遥", Action: "编辑", Resource: "管理员", Target: "梁雨桐", Detail: "更新联系邮箱", CreatedAt: ago(2.2)},
		{ID: "audit-demo-2", Actor: "周谨", Action: "登录", Resource: "管理员", Target: "周谨", Detail: "登录管理后台", CreatedAt: ago(25)},
		{ID: "audit-demo-3", Actor: "陈予安", Action: "配置权限", Resource: "角色", Target: "客服管理员", Detail: "更新角色权限", CreatedAt: ago(27)},
		{ID: "audit-demo-4", Actor: "陈予安", Action: "停用", Resource: "角色", Target: "临时协作", Detail: "角色已停用", CreatedAt: ago(187)},
	}
	return &state{Admins: admins, Roles: roles, Modules: modules, Menus: menus, Audit: audit}, nil
}

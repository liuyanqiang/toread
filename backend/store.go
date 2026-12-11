package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"

	"errors"
	"fmt"
	"os"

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

	username := strings.ToLower(strings.TrimSpace(os.Getenv("BOOTSTRAP_USERNAME")))
	password, err := secret("BOOTSTRAP_PASSWORD")
	if err != nil {
		return nil, err
	}
	if !usernamePattern.MatchString(username) || jsStringLength(password) < 16 || jsStringLength(password) > 128 {
		return nil, errors.New("first startup requires BOOTSTRAP_USERNAME and a 16–128 character BOOTSTRAP_PASSWORD")
	}
	digest, err := passwordHash(password)
	if err != nil {
		return nil, err
	}
	owner := admin{ID: newID(), Username: username, Name: username, Status: "enabled", RoleIDs: []string{ownerRole}, System: true, CreatedAt: timestamp(), PasswordDigest: digest}
	return &state{Admins: []admin{owner}, Roles: roles, Modules: modules, Menus: menus}, nil
}

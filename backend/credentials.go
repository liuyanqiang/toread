package main

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func localCredentialRequest(r *http.Request) bool {
	// The API listens on loopback. The Vite and Nginx proxies also append the
	// actual client IP, so an incoming LAN request cannot claim to be local.
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(ip).IsLoopback() {
		return false
	}
	host := (&url.URL{Host: r.Host}).Hostname()
	if !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback() {
		return false
	}
	for _, line := range r.Header.Values("X-Forwarded-For") {
		for _, addr := range strings.Split(line, ",") {
			if !net.ParseIP(strings.TrimSpace(addr)).IsLoopback() {
				return false
			}
		}
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, r.Host) {
			return false
		}
	}
	return true
}

func loadCredentialKey() ([]byte, error) {
	path := os.Getenv("ADMIN_CREDENTIAL_KEY_FILE")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, errCredentialKeyFile
		}
		path = filepath.Join(home, ".config", "toread", "credential.key")
	}
	return readCredentialKey(path)
}

func credentialTargetEnabled(s *state, item entry) bool {
	if (item.Kind != "database" && !isAIResource(item.Kind)) || item.Status != "enabled" || !slices.ContainsFunc(s.Projects, func(p project) bool {
		return p.ID == item.ProjectID && p.Status == "enabled"
	}) {
		return false
	}
	return item.ServiceID == "" || slices.ContainsFunc(s.Services, func(v service) bool {
		return v.ID == item.ServiceID && v.ProjectID == item.ProjectID && v.Status == "enabled"
	})
}

func (app *application) resourceCredentials(r *http.Request, current *access, id string, input map[string]any) (response, error) {
	if !current.owner {
		return response{}, resourceForbidden("仅超级管理员可访问资源凭据")
	}
	if !localCredentialRequest(r) {
		return response{}, resourceForbidden("资源凭据仅限本机访问，请使用本机地址或 SSH 隧道")
	}
	op, _ := input["operation"].(string)
	keyName, action := "credential_edit", ""
	switch op {
	case "reveal":
		keyName, action = "credential_view", "查看数据库凭据"
	case "save":
		action = "保存数据库凭据"
	case "clear":
		action = "清除数据库凭据"
	default:
		return response{}, invalidResource("请选择有效的凭据操作")
	}
	s := app.store.data
	if err := requireResourceKey(s, current, "entries", "read"); err != nil {
		return response{}, err
	}
	if err := requireResourceKey(s, current, "entries", keyName); err != nil {
		return response{}, err
	}
	index := slices.IndexFunc(s.Entries, func(e entry) bool { return e.ID == id })
	if index < 0 || !credentialTargetEnabled(s, s.Entries[index]) {
		return response{}, resourceForbidden("请确认资源、所属服务和项目都已启用，且资源类型支持凭据")
	}
	item := s.Entries[index]
	if isAIResource(item.Kind) {
		action = strings.Replace(action, "数据库", "应用", 1)
	}
	verify, _ := input["currentPassword"].(string)
	if verify == "" || jsStringLength(verify) > 128 || !checkPassword(verify, current.user.PasswordDigest) {
		return response{}, resourceForbidden("当前后台登录密码错误")
	}
	if op != "save" && item.CredentialCiphertext == "" {
		return response{}, invalidResource("此资源尚未保存凭据")
	}
	key, err := loadCredentialKey()
	if err != nil {
		return response{}, &apiError{status: http.StatusServiceUnavailable, message: "凭据密钥不可用，请检查服务端密钥文件及权限"}
	}
	defer clear(key)

	result := response{status: http.StatusNoContent}
	var ciphertext string
	if item.CredentialCiphertext != "" {
		// Never overwrite a record sealed with a different or missing key.
		account, password, err := openCredentials(key, item.ID, item.CredentialCiphertext)
		if err != nil {
			return response{}, resourceConflict("凭据无法解密，请核对密钥和备份")
		}
		if op == "reveal" {
			result = ok(map[string]string{"account": account, "password": password})
		}
	}
	if op == "save" {
		account, valid := fieldOr(input, "account", "").(string)
		password, _ := input["password"].(string)
		accountRequired := item.Kind == "database" && item.Engine != "redis" && item.Engine != "elasticsearch"
		if !valid || ((accountRequired || account != "") && strings.TrimSpace(account) == "") || jsStringLength(account) > 128 || password == "" || jsStringLength(password) > 512 {
			return response{}, invalidResource("请核对账号和密钥，账号最多 128 个字符，密码或密钥需为 1 至 512 个字符")
		}
		ciphertext, err = sealCredentials(key, item.ID, account, password)
		if err != nil {
			return response{}, invalidResource("凭据加密失败，请核对输入")
		}
	}
	// A reveal is only returned after its audit transaction has committed.
	if err := app.store.transact(func(next *state) error {
		if op != "reveal" {
			next.Entries[index].CredentialCiphertext = ciphertext
			next.Entries[index].HasCredentials = ciphertext != ""
		}
		recordAudit(next, current.user, action, "项目资源", item.Name, action)
		return nil
	}); err != nil {
		return response{}, err
	}
	return result, nil
}

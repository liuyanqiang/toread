package service

import (
	"slices"
	"strings"

	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
)

func credentialTargetEnabled(s *domain.State, item domain.Entry) bool {
	if (item.Kind != "database" && !isAIResource(item.Kind)) || item.Status != "enabled" || !slices.ContainsFunc(s.Projects, func(p domain.Project) bool {
		return p.ID == item.ProjectID && p.Status == "enabled"
	}) {
		return false
	}
	return item.ServiceID == "" || slices.ContainsFunc(s.Services, func(v domain.Service) bool {
		return v.ID == item.ServiceID && v.ProjectID == item.ProjectID && v.Status == "enabled"
	})
}

// ResourceCredentials updates a transaction snapshot. The caller must commit
// the audit log before sending any revealed value to the client.
func ResourceCredentials(s *domain.State, current *Access, id string, input map[string]any, key []byte) (map[string]string, error) {
	op, _ := input["operation"].(string)
	if op != "reveal" && !current.owner {
		return nil, resourceForbidden("仅超级管理员可修改或清除凭据")
	}
	keyName, action := "credential_edit", ""
	switch op {
	case "reveal":
		keyName, action = "credential_view", "查看数据库凭据"
	case "save":
		action = "保存数据库凭据"
	case "clear":
		action = "清除数据库凭据"
	default:
		return nil, invalidResource("请选择有效的凭据操作")
	}
	if err := RequireResourceKey(s, current, "entries", "read"); err != nil {
		return nil, err
	}
	if err := RequireResourceKey(s, current, "entries", keyName); err != nil {
		return nil, err
	}
	index := slices.IndexFunc(s.Entries, func(e domain.Entry) bool { return e.ID == id })
	if index < 0 || !credentialTargetEnabled(s, s.Entries[index]) {
		return nil, resourceForbidden("请确认资源、所属服务和项目都已启用，且资源类型支持凭据")
	}
	item := s.Entries[index]
	if isAIResource(item.Kind) {
		action = strings.Replace(action, "数据库", "应用", 1)
	}
	if op != "reveal" {
		verify, _ := input["currentPassword"].(string)
		if verify == "" || jsStringLength(verify) > 128 || !security.CheckPassword(verify, current.user.PasswordDigest) {
			return nil, resourceForbidden("当前后台登录密码错误")
		}
	}
	if op != "save" && item.CredentialCiphertext == "" {
		return nil, invalidResource("此资源尚未保存凭据")
	}
	if len(key) != security.CredentialKeySize {
		return nil, &Error{Kind: ServiceUnavailable, Message: "未配置凭据密钥，请在后端配置中填写 credentials.key 并重启服务"}
	}

	var result map[string]string
	var ciphertext string
	if item.CredentialCiphertext != "" {
		// Never overwrite a record sealed with a different or missing key.
		account, password, err := security.OpenCredentials(key, item.ID, item.CredentialCiphertext)
		if err != nil {
			return nil, resourceConflict("凭据无法解密，请核对密钥和备份")
		}
		if op == "reveal" {
			result = map[string]string{"account": account, "password": password}
		}
	}
	if op == "save" {
		account, valid := fieldOr(input, "account", "").(string)
		password, _ := input["password"].(string)
		accountRequired := item.Kind == "database" && item.Engine != "redis" && item.Engine != "elasticsearch"
		if !valid || ((accountRequired || account != "") && strings.TrimSpace(account) == "") || jsStringLength(account) > 128 || password == "" || jsStringLength(password) > 512 {
			return nil, invalidResource("请核对账号和密钥，账号最多 128 个字符，密码或密钥需为 1 至 512 个字符")
		}
		var err error
		ciphertext, err = security.SealCredentials(key, item.ID, account, password)
		if err != nil {
			return nil, invalidResource("凭据加密失败，请核对输入")
		}
	}

	if op != "reveal" {
		s.Entries[index].CredentialCiphertext = ciphertext
		s.Entries[index].HasCredentials = ciphertext != ""
	}
	recordAudit(s, current.user, action, "项目资源", item.Name, action)
	return result, nil
}

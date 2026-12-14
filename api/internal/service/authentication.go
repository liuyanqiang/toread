package service

import (
	"slices"
	"strings"

	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
)

// Login authenticates against the current snapshot and records the login
// in the same transaction as the last-login timestamp.
func Login(data *domain.State, input map[string]any, dummyDigest string) (*Access, error) {
	username, usernameOK := input["username"].(string)
	password, passwordOK := input["password"].(string)
	if !usernameOK || jsStringLength(username) > 40 || !passwordOK || jsStringLength(password) > 128 {
		return nil, &Error{Kind: Unauthorized, Message: "账号或密码错误"}
	}

	index := -1
	digest := dummyDigest
	username = strings.ToLower(strings.TrimSpace(username))
	for i, entry := range data.Admins {
		if entry.Username == username {
			index, digest = i, entry.PasswordDigest
			break
		}
	}
	if !security.CheckPassword(password, digest) || index < 0 || data.Admins[index].Status != "enabled" {
		return nil, &Error{Kind: Unauthorized, Message: "账号或密码错误，或账号已停用"}
	}

	user := &data.Admins[index]
	now := timestamp()
	user.LastLoginAt = &now
	recordAudit(data, *user, "登录", "管理员", user.Name, "登录管理后台")
	return AccessFor(data, *user), nil
}

func ChangePassword(data *domain.State, current *Access, input map[string]any) error {
	oldPassword, _ := input["currentPassword"].(string)
	newPassword, _ := input["newPassword"].(string)
	if oldPassword == "" || jsStringLength(oldPassword) > 128 {
		return invalidResource("请输入有效的当前密码")
	}
	if length := jsStringLength(newPassword); length < 8 || length > 128 {
		return invalidResource("新密码需为 8 至 128 个字符")
	}

	admins := data.Admins
	index := slices.IndexFunc(admins, func(user domain.Admin) bool { return user.ID == current.user.ID })
	if index < 0 || !security.CheckPassword(oldPassword, admins[index].PasswordDigest) {
		return invalidResource("当前密码错误")
	}
	if oldPassword == newPassword {
		return invalidResource("新密码不能与当前密码相同")
	}
	digest, err := security.PasswordHash(newPassword)
	if err != nil {
		return err
	}

	user := &data.Admins[index]
	user.PasswordDigest = digest
	recordAudit(data, *user, "修改密码", "管理员", user.Name, "修改本人登录密码")
	return nil
}

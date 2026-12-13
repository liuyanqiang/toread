package main

import (
	"net/http"
	"slices"
)

func (app *application) changePassword(current *access, input map[string]any) (response, error) {
	oldPassword, _ := input["currentPassword"].(string)
	newPassword, _ := input["newPassword"].(string)
	if oldPassword == "" || jsStringLength(oldPassword) > 128 {
		return response{}, invalidResource("请输入有效的当前密码")
	}
	if length := jsStringLength(newPassword); length < 8 || length > 128 {
		return response{}, invalidResource("新密码需为 8 至 128 个字符")
	}

	admins := app.store.data.Admins
	index := slices.IndexFunc(admins, func(user admin) bool { return user.ID == current.user.ID })
	if index < 0 || !checkPassword(oldPassword, admins[index].PasswordDigest) {
		return response{}, invalidResource("当前密码错误")
	}
	if oldPassword == newPassword {
		return response{}, invalidResource("新密码不能与当前密码相同")
	}
	digest, err := passwordHash(newPassword)
	if err != nil {
		return response{}, err
	}
	if err := app.store.transact(func(next *state) error {
		user := &next.Admins[index]
		user.PasswordDigest = digest
		recordAudit(next, *user, "修改密码", "管理员", user.Name, "修改本人登录密码")
		return nil
	}); err != nil {
		return response{}, err
	}
	app.revokeSessions(current.user.ID)
	return response{status: http.StatusNoContent, cookie: sessionCookie("", -1)}, nil
}

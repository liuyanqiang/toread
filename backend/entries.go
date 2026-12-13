package main

import (
	"math"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

func isAIResource(kind string) bool {
	return kind == "ai_application" || kind == "security_audit"
}

type entry struct {
	ModelNames           string `json:"modelNames"`
	ConnectionCommand    string `json:"connectionCommand"`
	ID                   string `json:"id"`
	ProjectID            string `json:"projectId"`
	ServiceID            string `json:"serviceId"`
	Project              string `json:"project"`
	Service              string `json:"service"`
	Name                 string `json:"name"`
	Kind                 string `json:"kind"`
	Environment          string `json:"environment"`
	URL                  string `json:"url"`
	ApplicationID        string `json:"applicationId"`
	Engine               string `json:"engine"`
	Host                 string `json:"host"`
	Port                 int    `json:"port"`
	DatabaseNames        string `json:"databaseNames"`
	ConnectionMethod     string `json:"connectionMethod"`
	AccountAlias         string `json:"accountAlias"`
	CredentialRef        string `json:"credentialRef"`
	HasCredentials       bool   `json:"hasCredentials"`
	CredentialCiphertext string `json:"-"`
	Owner                string `json:"owner"`
	Contact              string `json:"contact"`
	Status               string `json:"status"`
}

type entryOption struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Status string `json:"status"`
}

func isEntryDictionary(code string) bool {
	return code == "environment" || code == "resource_type" || code == "database_engine"
}

func isEntryOptionUsed(s *state, item dictionaryItem) bool {
	for _, d := range s.Dictionaries {
		if d.ID != item.DictionaryID || !isEntryDictionary(d.Code) {
			continue
		}
		for _, e := range s.Entries {
			if d.Code == "environment" && item.Value == e.Environment ||
				d.Code == "resource_type" && item.Value == e.Kind ||
				d.Code == "database_engine" && item.Value == e.Engine {
				return true
			}
		}
	}
	return false
}

func entryList(s *state) any {
	return map[string]any{
		"entries": resourceSlice(s.Entries), "options": entryOptions(s),
		"projects": projectOptions(s), "services": serviceOptions(s),
	}
}

// Retain disabled values for filtering and displaying existing records.
func entryOptions(s *state) map[string][]entryOption {
	options := make(map[string][]entryOption)
	for _, d := range listDictionaries(s) {
		if !isEntryDictionary(d.Code) {
			continue
		}
		options[d.Code] = []entryOption{}
		for _, item := range d.Items {
			status := item.Status
			if d.Status != "enabled" {
				status = "disabled"
			}
			options[d.Code] = append(options[d.Code], entryOption{item.Name, item.Value, status})
		}
	}
	return options
}

func validEntryOption(s *state, code, value, previous string) bool {
	if value != "" && value == previous {
		return true
	}
	for _, d := range s.Dictionaries {
		if d.Code != code || d.Status != "enabled" {
			continue
		}
		for _, item := range s.DictionaryItems {
			if item.DictionaryID == d.ID && item.Value == value && item.Status == "enabled" {
				return true
			}
		}
	}
	return false
}

var secretField = regexp.MustCompile(`(?i)(password|passwd|pwd|token|secret|api[-_]?key|access[-_]?key|signature|authorization|密码|密钥)$`)
var inlineSecret = regexp.MustCompile(`(?i)(password|passwd|pwd|token|secret([-_]?key)?|api[-_ ]?key|app[-_]?key|access[-_]?key([-_]?id)?|signature|authorization|\b[as]k|密码|密钥)\s*[:=：]|\bsk-[\w-]{16,}|://[^/\s]*@|-----BEGIN [A-Z ]*PRIVATE KEY-----`)

func validateEntryInput(input map[string]any) error {
	for key, raw := range input {
		value, _ := raw.(string)
		if secretField.MatchString(key) || inlineSecret.MatchString(value) {
			return invalidResource("普通字段不能包含密码或密钥，请由超级管理员在资源详情中单独保存凭据")
		}
	}
	return nil
}

func parseEntryURL(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || strings.ContainsAny(raw, " \\") {
		return nil
	}
	decoded, err := url.QueryUnescape(raw)
	if err != nil || inlineSecret.MatchString(decoded) {
		return nil
	}
	return u
}

var applicationIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func (m resourceMutation) k8sApplicationID(u *url.URL, previous string) (string, error) {
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", invalidResource("K8s 地址的查询参数格式错误")
	}
	ids := query["id"]
	if len(ids) > 1 || (len(ids) == 1 && ids[0] == "") {
		return "", invalidResource("K8s 地址只能包含一个非空的 id 参数")
	}
	// An updated URL can identify a new application even on a partial update.
	if len(ids) == 1 {
		previous = ids[0]
	}
	id, err := resourceString(fieldOr(m.input, "applicationId", previous), "应用 ID", 64, false)
	if err != nil {
		return "", err
	}
	if len(ids) == 1 {
		if id != "" && id != ids[0] {
			return "", invalidResource("应用 ID 与 K8s 地址中的 id 不一致")
		}
		id = ids[0]
	}
	if !applicationIDPattern.MatchString(id) {
		return "", invalidResource("应用 ID 需为 1 至 64 个字母、数字、点、下划线或短横线")
	}
	return id, nil
}

func (m resourceMutation) linkEntry(next *entry, old entry) error {
	// Project and service names are display fields derived from the selected IDs.
	if name, ok := m.input["project"]; ok && name != old.Project && m.input["projectId"] == nil {
		return invalidResource("请通过项目 ID 选择所属项目")
	}
	if name, ok := m.input["service"]; ok && name != old.Service {
		if _, present := m.input["serviceId"]; !present {
			return invalidResource("请通过服务 ID 选择所属服务")
		}
	}
	f := resourceForm{input: m.input}
	next.ProjectID = f.text("projectId", old.ProjectID, "所属项目", 128, true)
	next.ServiceID = f.text("serviceId", old.ServiceID, "所属服务", 128, false)
	if raw, present := m.input["serviceId"]; present && raw == nil {
		next.ServiceID = ""
	}
	if f.err != nil {
		return f.err
	}
	unchanged := next.ProjectID == old.ProjectID && next.ServiceID == old.ServiceID
	p, err := selectedProject(m.state, next.ProjectID, unchanged)
	if err != nil {
		return err
	}
	next.Project, next.Service = p.Name, ""
	if next.ServiceID != "" {
		index := slices.IndexFunc(m.state.Services, func(v service) bool {
			return v.ID == next.ServiceID && v.ProjectID == next.ProjectID
		})
		if index < 0 || !unchanged && m.state.Services[index].Status != "enabled" {
			return invalidResource("请选择该项目下已启用的服务")
		}
		next.Service = m.state.Services[index].Name
	}
	return nil
}

func (m resourceMutation) entry(old entry) (entry, error) {
	next := old
	for _, key := range []string{"account", "credentials", "credentialCiphertext", "ak", "sk", "apiKey", "accessKey", "key", "secretKey"} {
		if _, supplied := m.input[key]; supplied {
			return next, invalidResource("请通过独立凭据窗口保存账号和密钥")
		}
	}
	if err := validateEntryInput(m.input); err != nil {
		return next, err
	}
	if m.operation == "toggle" {
		status, err := parseResourceStatus(m.input["status"])
		next.Status = status
		return next, err
	}
	if m.operation == "create" {
		next.ID, next.Status = newID(), "enabled"
	}
	if status, ok := m.input["status"]; ok && status != next.Status {
		return next, invalidResource("请使用启用与停用操作修改状态")
	}
	if err := m.linkEntry(&next, old); err != nil {
		return next, err
	}
	f := resourceForm{input: m.input}
	next.Name = f.text("name", old.Name, "资源名称", 96, true)
	next.Kind = f.text("kind", old.Kind, "资源类型", 128, true)
	next.Environment = f.text("environment", old.Environment, "部署环境", 128, true)
	next.Owner = f.text("owner", old.Owner, "对接人", 96, next.Kind == "contact")
	next.Contact = f.text("contact", old.Contact, "联系方式", 128, false)
	next.AccountAlias = f.text("accountAlias", old.AccountAlias, "账号别名", 96, false)
	next.CredentialRef = f.text("credentialRef", old.CredentialRef, "凭据引用", 128, false)
	needsURL := next.Kind == "repository" || next.Kind == "monitor" || next.Kind == "ticket" || next.Kind == "document" || next.Kind == "k8s"
	next.URL = f.text("url", old.URL, "链接地址", 1024, needsURL)
	if f.err != nil {
		return next, f.err
	}
	if !validEntryOption(m.state, "resource_type", next.Kind, old.Kind) || !validEntryOption(m.state, "environment", next.Environment, old.Environment) {
		return next, invalidResource("请选择已启用的资源类型和部署环境")
	}
	if old.CredentialCiphertext != "" && (old.Kind != next.Kind || old.Environment != next.Environment ||
		old.ProjectID != next.ProjectID || old.ServiceID != next.ServiceID || old.URL != next.URL) {
		return next, resourceConflict("请先清除已保存的凭据，再更换资源类型、环境、归属或链接")
	}

	next.ApplicationID, next.ModelNames, next.ConnectionCommand = "", "", ""
	if isAIResource(next.Kind) {
		next.ApplicationID = f.text("applicationId", old.ApplicationID, "应用标识", 64, false)
		next.ModelNames = f.text("modelNames", old.ModelNames, "模型名称", 2048, false)
		if f.err != nil {
			return next, f.err
		}
		if next.ApplicationID != "" && !applicationIDPattern.MatchString(next.ApplicationID) {
			return next, invalidResource("应用标识仅支持字母、数字、点、下划线和短横线")
		}
		if old.CredentialCiphertext != "" && old.ApplicationID != next.ApplicationID {
			return next, resourceConflict("请先清除已保存的凭据，再更换应用标识")
		}
	}
	if next.URL != "" {
		u := parseEntryURL(next.URL)
		if u == nil {
			return next, invalidResource("请填写不含凭据的 HTTP 或 HTTPS 地址")
		}
		if next.Kind == "k8s" {
			id, err := m.k8sApplicationID(u, old.ApplicationID)
			if err != nil {
				return next, err
			}
			next.ApplicationID = id
		}
	}
	if next.Kind != "database" {
		next.Host, next.Engine, next.Port, next.DatabaseNames, next.ConnectionMethod = "", "", 0, "", ""
		if next.URL == "" && next.Owner == "" && !isAIResource(next.Kind) {
			return next, invalidResource("请填写链接地址或对接人")
		}
		return next, nil
	}
	next.Engine = f.text("engine", old.Engine, "数据库类型", 128, true)
	next.Host = f.text("host", old.Host, "主机地址", 255, true)
	next.DatabaseNames = f.text("databaseNames", old.DatabaseNames, "库名", 512, true)
	next.ConnectionMethod = f.text("connectionMethod", old.ConnectionMethod, "连接方式", 255, false)
	if f.err != nil {
		return next, f.err
	}
	if !validEntryOption(m.state, "database_engine", next.Engine, old.Engine) {
		return next, invalidResource("请选择已启用的数据库类型")
	}
	if net.ParseIP(next.Host) == nil && strings.ContainsAny(next.Host, " \t\r\n@/?#:\\") {
		return next, invalidResource("主机地址只需填写域名或 IP")
	}
	port, ok := fieldOr(m.input, "port", float64(old.Port)).(float64)
	if !ok || port != math.Trunc(port) || port < 1 || port > 65535 {
		return next, invalidResource("端口应为 1 至 65535 的整数")
	}
	next.Port = int(port)
	if old.CredentialCiphertext != "" && (old.Engine != next.Engine || old.Host != next.Host ||
		old.Port != next.Port || old.DatabaseNames != next.DatabaseNames) {
		return next, resourceConflict("请先清除已保存的凭据，再更换数据库连接目标")
	}
	next.ConnectionCommand = databaseCommand(next)
	return next, nil
}

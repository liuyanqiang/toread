package service

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf16"
)

var (
	resourceCodePattern = regexp.MustCompile("^[a-z][a-z0-9_-]{1,47}$")
	usernamePattern     = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{1,39}$")
	emailPattern        = regexp.MustCompile(`^[^@\s]+@[^@\s.]+(?:\.[^@\s.]+)+$`)
	menuPathPattern     = regexp.MustCompile(`^/[a-zA-Z0-9_-]+(?:/[a-zA-Z0-9_-]+)*$`)
	reservedPathPattern = regexp.MustCompile(`(?i)^/(api|assets|login)(/|$)`)
)

func jsStringLength(value string) int {
	size := 0
	for _, character := range value {
		size += utf16.RuneLen(character)
	}
	return size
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

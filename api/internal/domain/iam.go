package domain

const OwnerRole = "role-owner"

type Admin struct {
	ID             string   `json:"id"`
	Username       string   `json:"username"`
	Name           string   `json:"name"`
	Email          string   `json:"email"`
	Status         string   `json:"status"`
	RoleIDs        []string `json:"roleIds"`
	LastLoginAt    *string  `json:"lastLoginAt"`
	CreatedAt      string   `json:"createdAt"`
	System         bool     `json:"system"`
	PasswordDigest string   `json:"-"`
}

type Role struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Code           string   `json:"code"`
	Description    string   `json:"description"`
	PermissionKeys []string `json:"permissionKeys"`
	Status         string   `json:"status"`
	System         bool     `json:"system"`
}

type Module struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Sort        int    `json:"sort"`
	Status      string `json:"status"`
	System      bool   `json:"system"`
}

type Menu struct {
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
	Actions  []MenuAction `json:"actions"`
}

type MenuAction struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type AuditEntry struct {
	ID        string `json:"id"`
	Actor     string `json:"actor"`
	Action    string `json:"action"`
	Resource  string `json:"resource"`
	Target    string `json:"target"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"createdAt"`
}

func ModuleKey(item Module) string {
	return item.Code + ".access"
}

func MenuKey(item Menu) string {
	return item.Code + ".read"
}

func ActionKey(item Menu, code string) string {
	return item.Code + "." + code
}

func MenusByID(s *State) map[string]*Menu {
	byID := make(map[string]*Menu, len(s.Menus))
	for i := range s.Menus {
		item := &s.Menus[i]
		byID[item.ID] = item
	}
	return byID
}

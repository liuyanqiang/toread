package domain

type Dictionary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
	Status      string `json:"status"`
}

type DictionaryItem struct {
	ID           string `json:"id"`
	DictionaryID string `json:"dictionaryId"`
	Name         string `json:"name"`
	Value        string `json:"value"`
	Description  string `json:"description"`
	Sort         int    `json:"sort"`
	Status       string `json:"status"`
}

type Project struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
	Owner       string `json:"owner"`
	Status      string `json:"status"`
}

type Service struct {
	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
	Owner       string `json:"owner"`
	Contact     string `json:"contact"`
	Status      string `json:"status"`
}

type Entry struct {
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

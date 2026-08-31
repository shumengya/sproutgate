package models

type SecondaryEmailVerification struct {
	Account   string `json:"account"`
	Email     string `json:"email"`
	CodeHash  string `json:"codeHash"`
	ExpiresAt string `json:"expiresAt"`
	CreatedAt string `json:"createdAt"`
}

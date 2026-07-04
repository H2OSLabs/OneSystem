package oneapi

import "encoding/json"

// --- OneAPI API types ---

// User represents a OneAPI user.
type User struct {
	ID          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        int    `json:"role"`
	Status      int    `json:"status"`
	Email       string `json:"email"`
	Group       string `json:"group"`
	Quota       int64  `json:"quota"`
	UsedQuota   int64  `json:"used_quota"`
	AccessToken string `json:"access_token,omitempty"`
}

// CreateUserReq is the request to create a OneAPI user.
type CreateUserReq struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name,omitempty"`
	Email       string `json:"email,omitempty"`
	Group       string `json:"group,omitempty"`
	Quota       int64  `json:"quota,omitempty"`
}

// Token represents a OneAPI token.
type Token struct {
	ID             int    `json:"id"`
	Key            string `json:"key"`
	Name           string `json:"name"`
	Status         int    `json:"status"`
	RemainQuota    int64  `json:"remain_quota"`
	UnlimitedQuota bool   `json:"unlimited_quota"`
	UsedQuota      int64  `json:"used_quota"`
	ExpiredTime    int64  `json:"expired_time"`
	Models         string `json:"models,omitempty"`
}

// ExportKey returns the API key with sk- prefix.
func (t *Token) ExportKey() string {
	if t.Key == "" {
		return ""
	}
	if len(t.Key) > 3 && t.Key[:3] == "sk-" {
		return t.Key
	}
	return "sk-" + t.Key
}

// CreateTokenReq is the request to create a OneAPI token.
type CreateTokenReq struct {
	Name           string `json:"name"`
	RemainQuota    int64  `json:"remain_quota"`
	ExpiredTime    int64  `json:"expired_time"`
	UnlimitedQuota bool   `json:"unlimited_quota"`
	Models         string `json:"models,omitempty"`
}

// TokenPatch is used for partial updates to a token.
type TokenPatch struct {
	Name           string `json:"name,omitempty"`
	RemainQuota    int64  `json:"remain_quota"`
	ExpiredTime    int64  `json:"expired_time"`
	UnlimitedQuota bool   `json:"unlimited_quota"`
	Models         string `json:"models,omitempty"`
	Status         int    `json:"status,omitempty"`
}

// Channel represents a OneAPI channel.
type Channel struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	Type         int     `json:"type"`
	Key          string  `json:"key"`
	BaseURL      string  `json:"base_url"`
	Status       int     `json:"status"`
	Balance      float64 `json:"balance"`
	Group        string  `json:"group"`
	Models       string  `json:"models"`
	ModelMapping string  `json:"model_mapping,omitempty"`
	Priority     int64   `json:"priority"`
	Weight       uint    `json:"weight"`
	SystemPrompt string  `json:"system_prompt,omitempty"`
}

// CreateChannelReq is the request to create a OneAPI channel.
type CreateChannelReq struct {
	Type         int     `json:"type"`
	Name         string  `json:"name"`
	Key          string  `json:"key"`
	BaseURL      string  `json:"base_url"`
	Models       string  `json:"models"`
	Group        string  `json:"group"`
	ModelMapping string  `json:"model_mapping,omitempty"`
	Priority     int64   `json:"priority,omitempty"`
	Weight       uint    `json:"weight,omitempty"`
	Balance      float64 `json:"balance,omitempty"`
	Status       int     `json:"status,omitempty"`
	SystemPrompt string  `json:"system_prompt,omitempty"`
}

// ChannelPatch is used for partial updates to a channel.
type ChannelPatch struct {
	ID           int     `json:"id"`
	Type         int     `json:"type,omitempty"`
	Name         string  `json:"name,omitempty"`
	Key          string  `json:"key,omitempty"`
	BaseURL      string  `json:"base_url,omitempty"`
	Models       string  `json:"models,omitempty"`
	Group        string  `json:"group,omitempty"`
	ModelMapping string  `json:"model_mapping,omitempty"`
	Priority     int64   `json:"priority,omitempty"`
	Weight       uint    `json:"weight,omitempty"`
	Balance      float64 `json:"balance,omitempty"`
	Status       int     `json:"status,omitempty"`
	SystemPrompt string  `json:"system_prompt,omitempty"`
}

// Envelope is the standard OneAPI response wrapper.
type Envelope struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

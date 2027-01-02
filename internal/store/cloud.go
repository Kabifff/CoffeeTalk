// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/Kabifff/CoffeeTalk/internal/cloud"
)

const cloudSchema = `
CREATE TABLE IF NOT EXISTS cloud_config(
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  data TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cloud_usage(
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  month TEXT NOT NULL,
  data TEXT NOT NULL
);
`

// ErrCloudLocked means the user's cloud settings/keys are encrypted and their account keys aren't open yet.
var ErrCloudLocked = errors.New("your cloud settings are locked: sign in with your password once so CoffeeTalk can open them")

// CloudProviderConfig holds one user's settings and encrypted API key for a cloud provider.
type CloudProviderConfig struct {
	APIKey        string  `json:"apiKey,omitempty"`
	Model         string  `json:"model,omitempty"`
	ModelName     string  `json:"modelName,omitempty"`
	Persona       string  `json:"persona,omitempty"`
	CustomPersona string  `json:"customPersona,omitempty"`
	PriceIn       float64 `json:"priceIn,omitempty"`
	PriceOut      float64 `json:"priceOut,omitempty"`
}

// CloudConfig holds one user's BYOK cloud providers, Private Mode, routing, privacy, and monthly budget limits.
type CloudConfig struct {
	PrivateMode        bool                           `json:"privateMode"`
	PreferredRoute     string                         `json:"preferredRoute"` // "", "local", "claude", "chatgpt", "gemini"
	ReplyTokens        int                            `json:"replyTokens"`
	ContextTurns       int                            `json:"contextTurns"`       // prior turns sent to cloud (0, 6, 12, 30)
	LocalPersona       string                         `json:"localPersona"`       // persona preset for local CoffeeTalk
	LocalCustomPersona string                         `json:"localCustomPersona"` // custom style instructions for local CoffeeTalk
	RetentionDays      int                            `json:"retentionDays"`      // auto-delete unpinned chats older than N days (0 = off)
	IncognitoDefault   bool                           `json:"incognitoDefault"`   // start new chats & voice turns as temporary/unsaved
	Aliases            map[string]string              `json:"aliases,omitempty"`  // custom spoken names for local/claude/chatgpt/gemini
	LimitRequests      int                            `json:"limitRequests"`
	LimitDollars       float64                        `json:"limitDollars"`
	Providers          map[string]CloudProviderConfig `json:"providers"`
}

// DefaultCloudConfig returns fresh defaults with no cloud keys configured.
func DefaultCloudConfig() *CloudConfig {
	return &CloudConfig{
		ReplyTokens:  1024,
		ContextTurns: 12,
		LocalPersona: "standard",
		Providers:    map[string]CloudProviderConfig{},
		Aliases:      map[string]string{},
	}
}

func (c *CloudConfig) tidy() {
	if c.Providers == nil {
		c.Providers = map[string]CloudProviderConfig{}
	}
	if c.ReplyTokens < 256 || c.ReplyTokens > 8192 {
		c.ReplyTokens = 1024
	}
	if c.ContextTurns < 0 || c.ContextTurns > 60 {
		c.ContextTurns = 12
	}
	c.LocalPersona = strings.TrimSpace(c.LocalPersona)
	if c.LocalPersona == "" {
		c.LocalPersona = "standard"
	}
	c.LocalCustomPersona = cut(strings.TrimSpace(c.LocalCustomPersona), 1500)
	switch c.RetentionDays {
	case 0, 30, 90, 365:
	default:
		c.RetentionDays = 0
	}
	cleanAliases := map[string]string{}
	for _, key := range []string{"local", cloud.ProviderClaude, cloud.ProviderChatGPT, cloud.ProviderGemini} {
		if v := cut(strings.TrimSpace(c.Aliases[key]), 40); v != "" {
			cleanAliases[key] = v
		}
	}
	c.Aliases = cleanAliases
	if c.LimitRequests < 0 {
		c.LimitRequests = 0
	}
	if c.LimitDollars < 0 {
		c.LimitDollars = 0
	}
	if c.PreferredRoute != "" && c.PreferredRoute != "local" && !cloud.ValidProvider(c.PreferredRoute) {
		c.PreferredRoute = ""
	}
	clean := map[string]CloudProviderConfig{}
	for _, p := range cloud.Providers {
		pc, ok := c.Providers[p]
		if !ok {
			continue
		}
		pc.APIKey = strings.TrimSpace(pc.APIKey)
		pc.Model = strings.TrimSpace(pc.Model)
		pc.ModelName = strings.TrimSpace(pc.ModelName)
		pc.Persona = strings.TrimSpace(pc.Persona)
		if pc.Persona == "" {
			pc.Persona = "standard"
		}
		pc.CustomPersona = cut(strings.TrimSpace(pc.CustomPersona), 1500)
		if pc.PriceIn < 0 {
			pc.PriceIn = 0
		}
		if pc.PriceOut < 0 {
			pc.PriceOut = 0
		}
		clean[p] = pc
	}
	c.Providers = clean
}

// ReadyProviders returns the IDs of cloud providers that have both an API key and a chosen model.
func (c *CloudConfig) ReadyProviders() []string {
	var out []string
	for _, p := range cloud.Providers {
		pc := c.Providers[p]
		if pc.APIKey != "" && pc.Model != "" {
			out = append(out, p)
		}
	}
	return out
}

// Prices returns the per-million-token pricing map for providers where the user entered prices.
func (c *CloudConfig) Prices() map[string]cloud.Price {
	out := map[string]cloud.Price{}
	for _, p := range cloud.Providers {
		pc := c.Providers[p]
		if pc.PriceIn > 0 || pc.PriceOut > 0 {
			out[p] = cloud.Price{Input: pc.PriceIn, Output: pc.PriceOut}
		}
	}
	return out
}

// Limits returns the user's monthly cloud limits.
func (c *CloudConfig) Limits() cloud.Limits {
	return cloud.Limits{Requests: c.LimitRequests, Dollars: c.LimitDollars}
}

// GetCloudConfig reads a user's cloud provider configuration (or defaults if unset).
func (s *Store) GetCloudConfig(userID int64) (*CloudConfig, error) {
	var stored string
	err := s.DB.QueryRow(`SELECT data FROM cloud_config WHERE user_id=?`, userID).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultCloudConfig(), nil
	}
	if err != nil {
		return nil, err
	}
	text, ok := decryptText(s.accountAssistantKey(userID), stored, "cloud_config")
	if !ok {
		return nil, ErrCloudLocked
	}
	c := DefaultCloudConfig()
	if err := json.Unmarshal([]byte(text), c); err != nil {
		return nil, err
	}
	c.tidy()
	return c, nil
}

// SaveCloudConfig encrypts and saves a user's cloud provider configuration.
func (s *Store) SaveCloudConfig(userID int64, c *CloudConfig) error {
	key := s.accountAssistantKey(userID)
	if key == nil {
		var stored string
		if err := s.DB.QueryRow(`SELECT data FROM cloud_config WHERE user_id=?`, userID).Scan(&stored); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if isEncrypted(stored) {
			return ErrCloudLocked
		}
	}
	c.tidy()
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO cloud_config(user_id,data) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET data=excluded.data`,
		userID, encryptText(key, string(b), "cloud_config"))
	return err
}

// GetCloudUsage reads a user's monthly cloud usage counts for month ("YYYY-MM").
func (s *Store) GetCloudUsage(userID int64, month string) (cloud.UsageMonth, error) {
	var savedMonth, data string
	err := s.DB.QueryRow(`SELECT month, data FROM cloud_usage WHERE user_id=?`, userID).Scan(&savedMonth, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return cloud.NewUsageMonth(month), nil
	}
	if err != nil {
		return cloud.NewUsageMonth(month), err
	}
	if savedMonth != month {
		return cloud.NewUsageMonth(month), nil
	}
	var u cloud.UsageMonth
	if err := json.Unmarshal([]byte(data), &u); err != nil {
		return cloud.NewUsageMonth(month), nil
	}
	return u.ForMonth(month), nil
}

// SaveCloudUsage writes a user's monthly cloud usage counts.
func (s *Store) SaveCloudUsage(userID int64, u cloud.UsageMonth) error {
	b, err := json.Marshal(u)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO cloud_usage(user_id,month,data) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET month=excluded.month, data=excluded.data`,
		userID, u.Month, string(b))
	return err
}

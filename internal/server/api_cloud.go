// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/cloud"
	"github.com/Kabifff/CoffeeTalk/internal/store"
)

func (s *Server) cloudClient() *cloud.Client {
	if s.Cloud != nil {
		return s.Cloud
	}
	return cloud.NewClient()
}

type cloudProviderView struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	HasKey        bool    `json:"hasKey"`
	Model         string  `json:"model"`
	ModelName     string  `json:"modelName"`
	Ready         bool    `json:"ready"`
	Persona       string  `json:"persona"`
	CustomPersona string  `json:"customPersona"`
	PriceIn       float64 `json:"priceIn"`
	PriceOut      float64 `json:"priceOut"`
}

type cloudUsageView struct {
	Month         string               `json:"month"`
	Uses          map[string]cloud.Use `json:"uses"`
	Local         cloud.Use            `json:"local"`
	PaidRequests  int                  `json:"paidRequests"`
	Unreported    int                  `json:"unreported"`
	KnownCost     float64              `json:"knownCost"`
	EstimatedCost *float64             `json:"estimatedCost,omitempty"`
	NearLimit     bool                 `json:"nearLimit"`
	Refusal       string               `json:"refusal"`
}

type cloudStatusView struct {
	PrivateMode        bool                `json:"privateMode"`
	PreferredRoute     string              `json:"preferredRoute"`
	ReplyTokens        int                 `json:"replyTokens"`
	ContextTurns       int                 `json:"contextTurns"`
	LocalPersona       string              `json:"localPersona"`
	LocalCustomPersona string              `json:"localCustomPersona"`
	RetentionDays      int                 `json:"retentionDays"`
	IncognitoDefault   bool                `json:"incognitoDefault"`
	Aliases            map[string]string   `json:"aliases"`
	LimitRequests      int                 `json:"limitRequests"`
	LimitDollars       float64             `json:"limitDollars"`
	PrunedChats        int64               `json:"prunedChats,omitempty"`
	Providers          []cloudProviderView `json:"providers"`
	Personas           []cloud.Persona     `json:"personas"`
	Usage              cloudUsageView      `json:"usage"`
}

func (s *Server) cloudStatus(u *store.User) (*cloudStatusView, error) {
	cfg, err := s.St.GetCloudConfig(u.ID)
	if err != nil {
		return nil, err
	}
	month := cloud.CurrentMonth(time.Now())
	usage, err := s.St.GetCloudUsage(u.ID, month)
	if err != nil {
		return nil, err
	}
	prices := cfg.Prices()
	limits := cfg.Limits()

	provs := make([]cloudProviderView, 0, len(cloud.Providers))
	for _, id := range cloud.Providers {
		pc := cfg.Providers[id]
		persona := pc.Persona
		if persona == "" {
			persona = "standard"
		}
		provs = append(provs, cloudProviderView{
			ID:            id,
			Name:          cloud.ProviderName(id),
			HasKey:        pc.APIKey != "",
			Model:         pc.Model,
			ModelName:     pc.ModelName,
			Ready:         pc.APIKey != "" && pc.Model != "",
			Persona:       persona,
			CustomPersona: pc.CustomPersona,
			PriceIn:       pc.PriceIn,
			PriceOut:      pc.PriceOut,
		})
	}
	uv := cloudUsageView{
		Month:        usage.Month,
		Uses:         usage.Uses,
		Local:        usage.LocalUse(),
		PaidRequests: usage.PaidRequests(),
		Unreported:   usage.UnreportedTotal(),
		KnownCost:    usage.KnownCost(prices),
		NearLimit:    usage.NearLimit(limits, prices),
		Refusal:      usage.Refusal(limits, prices),
	}
	if est, ok := usage.EstimatedCost(prices); ok {
		uv.EstimatedCost = &est
	}
	aliases := cfg.Aliases
	if aliases == nil {
		aliases = map[string]string{}
	}
	return &cloudStatusView{
		PrivateMode:        cfg.PrivateMode,
		PreferredRoute:     cfg.PreferredRoute,
		ReplyTokens:        cfg.ReplyTokens,
		ContextTurns:       cfg.ContextTurns,
		LocalPersona:       cfg.LocalPersona,
		LocalCustomPersona: cfg.LocalCustomPersona,
		RetentionDays:      cfg.RetentionDays,
		IncognitoDefault:   cfg.IncognitoDefault,
		Aliases:            aliases,
		LimitRequests:      cfg.LimitRequests,
		LimitDollars:       cfg.LimitDollars,
		Providers:          provs,
		Personas:           cloud.Personas,
		Usage:              uv,
	}, nil
}

func (s *Server) handleGetCloud(w http.ResponseWriter, r *http.Request, u *store.User) {
	view, err := s.cloudStatus(u)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, store.ErrCloudLocked) {
			code = http.StatusConflict
		}
		writeErr(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type cloudProviderPatch struct {
	APIKey        *string  `json:"apiKey"`
	ClearKey      bool     `json:"clearKey"`
	Model         *string  `json:"model"`
	ModelName     *string  `json:"modelName"`
	Persona       *string  `json:"persona"`
	CustomPersona *string  `json:"customPersona"`
	PriceIn       *float64 `json:"priceIn"`
	PriceOut      *float64 `json:"priceOut"`
}

type cloudPatch struct {
	PrivateMode        *bool                         `json:"privateMode"`
	PreferredRoute     *string                       `json:"preferredRoute"`
	ReplyTokens        *int                          `json:"replyTokens"`
	ContextTurns       *int                          `json:"contextTurns"`
	LocalPersona       *string                       `json:"localPersona"`
	LocalCustomPersona *string                       `json:"localCustomPersona"`
	RetentionDays      *int                          `json:"retentionDays"`
	IncognitoDefault   *bool                         `json:"incognitoDefault"`
	Aliases            map[string]string             `json:"aliases"`
	LimitRequests      *int                          `json:"limitRequests"`
	LimitDollars       *float64                      `json:"limitDollars"`
	Providers          map[string]cloudProviderPatch `json:"providers"`
}

func (s *Server) handlePutCloud(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in cloudPatch
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.cloudMu.Lock()
	cfg, err := s.St.GetCloudConfig(u.ID)
	if err != nil {
		s.cloudMu.Unlock()
		code := http.StatusInternalServerError
		if errors.Is(err, store.ErrCloudLocked) {
			code = http.StatusConflict
		}
		writeErr(w, code, err.Error())
		return
	}
	if in.PrivateMode != nil {
		cfg.PrivateMode = *in.PrivateMode
	}
	if in.PreferredRoute != nil {
		cfg.PreferredRoute = strings.TrimSpace(*in.PreferredRoute)
	}
	if in.ReplyTokens != nil {
		cfg.ReplyTokens = *in.ReplyTokens
	}
	if in.ContextTurns != nil {
		cfg.ContextTurns = *in.ContextTurns
	}
	if in.LocalPersona != nil {
		cfg.LocalPersona = strings.TrimSpace(*in.LocalPersona)
	}
	if in.LocalCustomPersona != nil {
		cfg.LocalCustomPersona = *in.LocalCustomPersona
	}
	retentionChanged := false
	if in.RetentionDays != nil {
		cfg.RetentionDays = *in.RetentionDays
		retentionChanged = true
	}
	if in.IncognitoDefault != nil {
		cfg.IncognitoDefault = *in.IncognitoDefault
	}
	if in.Aliases != nil {
		if cfg.Aliases == nil {
			cfg.Aliases = map[string]string{}
		}
		for k, v := range in.Aliases {
			cfg.Aliases[k] = strings.TrimSpace(v)
		}
	}
	if in.LimitRequests != nil {
		cfg.LimitRequests = *in.LimitRequests
	}
	if in.LimitDollars != nil {
		cfg.LimitDollars = *in.LimitDollars
	}
	for id, p := range in.Providers {
		if !cloud.ValidProvider(id) {
			continue
		}
		cur := cfg.Providers[id]
		if p.ClearKey {
			cur.APIKey = ""
		} else if p.APIKey != nil && strings.TrimSpace(*p.APIKey) != "" {
			cur.APIKey = strings.TrimSpace(*p.APIKey)
		}
		if p.Model != nil {
			cur.Model = strings.TrimSpace(*p.Model)
		}
		if p.ModelName != nil {
			cur.ModelName = strings.TrimSpace(*p.ModelName)
		}
		if p.Persona != nil {
			cur.Persona = strings.TrimSpace(*p.Persona)
		}
		if p.CustomPersona != nil {
			cur.CustomPersona = *p.CustomPersona
		}
		if p.PriceIn != nil {
			cur.PriceIn = *p.PriceIn
		}
		if p.PriceOut != nil {
			cur.PriceOut = *p.PriceOut
		}
		cfg.Providers[id] = cur
	}
	err = s.St.SaveCloudConfig(u.ID, cfg)
	retentionDays := cfg.RetentionDays
	s.cloudMu.Unlock()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var pruned int64
	if retentionChanged && retentionDays > 0 {
		pruned, _ = s.St.PruneOldChats(u.ID, retentionDays)
		if pruned > 0 {
			s.syncChats(u.ID)
		}
	}
	view, err := s.cloudStatus(u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	view.PrunedChats = pruned
	writeJSON(w, http.StatusOK, view)
}

// recordLocalUsage tracks free local CoffeeTalk requests in the monthly ledger without counting toward paid limits.
func (s *Server) recordLocalUsage(u *store.User, inTok, outTok int64, answered bool) {
	if u == nil {
		return
	}
	month := cloud.CurrentMonth(time.Now())
	var tok *cloud.Tokens
	if inTok > 0 || outTok > 0 {
		inCopy, outCopy := inTok, outTok
		tok = &cloud.Tokens{Input: &inCopy, Output: &outCopy}
	}
	s.cloudMu.Lock()
	defer s.cloudMu.Unlock()
	cur, err := s.St.GetCloudUsage(u.ID, month)
	if err != nil {
		return
	}
	cur = cur.Started("local").Finished("local", tok, answered)
	_ = s.St.SaveCloudUsage(u.ID, cur)
}

// maybePruneChats applies a user's optional auto-retention setting at most once per hour.
func (s *Server) maybePruneChats(u *store.User) {
	if u == nil {
		return
	}
	s.cloudMu.Lock()
	if s.lastPruned == nil {
		s.lastPruned = map[int64]time.Time{}
	}
	if time.Since(s.lastPruned[u.ID]) < time.Hour {
		s.cloudMu.Unlock()
		return
	}
	s.lastPruned[u.ID] = time.Now()
	cfg, err := s.St.GetCloudConfig(u.ID)
	s.cloudMu.Unlock()
	if err != nil || cfg.RetentionDays <= 0 {
		return
	}
	_, _ = s.St.PruneOldChats(u.ID, cfg.RetentionDays)
}

// localPersonaPrompt returns the user's configured conversational style instructions for local CoffeeTalk, if any.
func (s *Server) localPersonaPrompt(u *store.User) string {
	if u == nil {
		return ""
	}
	cfg, err := s.St.GetCloudConfig(u.ID)
	if err != nil {
		return ""
	}
	return cloud.PersonaPrompt(cfg.LocalPersona, cfg.LocalCustomPersona)
}

func (s *Server) handleTestCloud(w http.ResponseWriter, r *http.Request, u *store.User) {
	provider := r.PathValue("provider")
	if !cloud.ValidProvider(provider) {
		writeErr(w, http.StatusBadRequest, "unknown cloud provider")
		return
	}
	var in struct {
		APIKey string `json:"apiKey"`
	}
	_ = readJSON(r, &in)
	key := strings.TrimSpace(in.APIKey)
	if key == "" {
		cfg, err := s.St.GetCloudConfig(u.ID)
		if err != nil {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		key = cfg.Providers[provider].APIKey
	}
	if key == "" {
		writeErr(w, http.StatusBadRequest, "Enter an API key for "+cloud.ProviderName(provider)+" first.")
		return
	}
	models, err := s.cloudClient().ListModels(r.Context(), provider, key)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models, "count": len(models)})
}

func (s *Server) handleResetCloudUsage(w http.ResponseWriter, r *http.Request, u *store.User) {
	month := cloud.CurrentMonth(time.Now())
	s.cloudMu.Lock()
	err := s.St.SaveCloudUsage(u.ID, cloud.NewUsageMonth(month))
	s.cloudMu.Unlock()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	view, err := s.cloudStatus(u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleRouteQuestion(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Question string `json:"question"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := s.St.GetCloudConfig(u.ID)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	month := cloud.CurrentMonth(time.Now())
	usage, _ := s.St.GetCloudUsage(u.ID, month)
	localModels, _ := s.St.ListModels()
	overBudget := usage.Refusal(cfg.Limits(), cfg.Prices()) != ""

	route := cloud.ChooseRoute(in.Question, cloud.RouteSituation{
		Preferred:   cfg.PreferredRoute,
		HasLocal:    len(localModels) > 0,
		ReadyCloud:  cfg.ReadyProviders(),
		Online:      true,
		PrivateOnly: cfg.PrivateMode,
		OverBudget:  overBudget,
	})
	writeJSON(w, http.StatusOK, route)
}

// askCloud enforces Private Mode, API key readiness, and monthly spending/request limits
// atomically before sending a request to a cloud provider, then records token counts.
func (s *Server) askCloud(ctx context.Context, u *store.User, provider, modelOverride string, turns []cloud.Turn, system string, maxTokens int) (cloud.Reply, string, error) {
	if !cloud.ValidProvider(provider) {
		return cloud.Reply{}, "", errors.New("unknown cloud provider")
	}
	month := cloud.CurrentMonth(time.Now())

	s.cloudMu.Lock()
	cfg, err := s.St.GetCloudConfig(u.ID)
	if err != nil {
		s.cloudMu.Unlock()
		return cloud.Reply{}, "", err
	}
	if cfg.PrivateMode {
		s.cloudMu.Unlock()
		return cloud.Reply{}, "", errors.New("Private mode is on, so " + cloud.ProviderName(provider) + " is blocked. Turn off Private mode in Settings to use cloud providers.")
	}
	pc := cfg.Providers[provider]
	if pc.APIKey == "" {
		s.cloudMu.Unlock()
		return cloud.Reply{}, "", errors.New(cloud.ProviderName(provider) + " needs an API key in Settings → Cloud providers.")
	}
	modelID := strings.TrimSpace(modelOverride)
	if modelID == "" {
		modelID = pc.Model
	}
	if modelID == "" {
		s.cloudMu.Unlock()
		return cloud.Reply{}, "", errors.New("Choose a model for " + cloud.ProviderName(provider) + " in Settings → Cloud providers.")
	}
	usage, err := s.St.GetCloudUsage(u.ID, month)
	if err != nil {
		s.cloudMu.Unlock()
		return cloud.Reply{}, "", err
	}
	if refusal := usage.Refusal(cfg.Limits(), cfg.Prices()); refusal != "" {
		s.cloudMu.Unlock()
		return cloud.Reply{}, "", errors.New(refusal)
	}
	// Reserve the request before calling out so parallel Roundtable requests cannot slip past limits.
	usage = usage.Started(provider)
	if err := s.St.SaveCloudUsage(u.ID, usage); err != nil {
		s.cloudMu.Unlock()
		return cloud.Reply{}, "", err
	}
	persona := cloud.PersonaPrompt(pc.Persona, pc.CustomPersona)
	if maxTokens <= 0 {
		maxTokens = cfg.ReplyTokens
	}
	key := pc.APIKey
	s.cloudMu.Unlock()

	if persona != "" {
		if system != "" {
			system = strings.TrimSpace(system + "\n\n" + persona)
		} else {
			system = persona
		}
	}

	reply, err := s.cloudClient().Ask(ctx, cloud.Request{
		Provider:  provider,
		Model:     modelID,
		Key:       key,
		Turns:     turns,
		System:    system,
		MaxTokens: maxTokens,
	})

	var tok *cloud.Tokens
	answered := err == nil
	if answered {
		tok = reply.Tokens
	} else {
		var noAns *cloud.NoAnswerError
		if errors.As(err, &noAns) {
			tok = noAns.Tokens
		}
	}
	s.cloudMu.Lock()
	if cur, gerr := s.St.GetCloudUsage(u.ID, month); gerr == nil {
		_ = s.St.SaveCloudUsage(u.ID, cur.Finished(provider, tok, answered))
	}
	s.cloudMu.Unlock()

	return reply, modelID, err
}

// writeCloudReply answers a regular CoffeeTalk chat turn using a configured cloud provider,
// keeping chat history encrypted locally while enforcing Private Mode and monthly budgets.
func (s *Server) writeCloudReply(ctx context.Context, c *store.Chat, mod *store.Model, provider, modelID string, history []store.Message, o replyOpts, emit func(event)) (*store.Message, error) {
	if o.User == nil {
		return nil, errors.New("sign in to use cloud providers")
	}
	emit(event{Type: "status", Text: "Asking " + cloud.ProviderName(provider) + "…"})
	prompt := c.SystemPrompt
	if prompt == "" {
		prompt = s.St.GetSetting("chat.systemPrompt", "")
	}
	if pp := s.projectPrompt(c); pp != "" {
		prompt = strings.TrimSpace(prompt + "\n\n" + pp)
	}
	if o.Voice {
		prompt = strings.TrimSpace(prompt + "\n\n" + voicePrompt)
	}
	if o.Whisper {
		prompt = strings.TrimSpace(prompt + "\n\n" + cloud.WhisperPrompt)
	}
	if prompt != "" {
		prompt = strings.ReplaceAll(prompt, "{{date}}", time.Now().Format("Monday, January 2, 2006"))
	}

	turns := make([]cloud.Turn, 0, len(history))
	for _, m := range history {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		turns = append(turns, cloud.Turn{Role: m.Role, Content: m.Content})
	}
	if len(turns) == 0 {
		return nil, errors.New("there's no message to answer")
	}
	contextTurns := 12
	if cfg, cerr := s.St.GetCloudConfig(o.User.ID); cerr == nil {
		contextTurns = cfg.ContextTurns
	}
	turns = cloud.TrimTurns(turns, contextTurns, cloud.DefaultContextChars)

	am := &store.Message{ChatID: c.ID, Role: "assistant", Model: mod.ID}
	if err := s.St.AddMessage(am); err != nil {
		return nil, err
	}
	emit(event{Type: "start", Message: am})

	started := time.Now()
	rep, _, err := s.askCloud(ctx, o.User, provider, modelID, turns, prompt, 0)
	if err != nil {
		am.Content = ""
		_ = s.St.UpdateMessage(am)
		return nil, err
	}
	emit(event{Type: "delta", Text: rep.Text})

	tokens := 0
	if rep.Tokens != nil && rep.Tokens.Output != nil {
		tokens = int(*rep.Tokens.Output)
	}
	elapsed := time.Since(started).Seconds()
	tps := 0.0
	if elapsed > 0 && tokens > 0 {
		tps = float64(tokens) / elapsed
	}
	am.Content = rep.Text
	am.Tokens = tokens
	am.TPS = tps
	if err := s.St.UpdateMessage(am); err != nil {
		Logf("saving a cloud reply: %v", err)
	}
	s.nameChat(c, history)
	emit(event{Type: "done", Message: am, Text: c.Title})
	return am, nil
}

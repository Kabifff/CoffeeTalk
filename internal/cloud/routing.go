// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package cloud

import (
	"regexp"
	"strings"
)

// WhisperPrompt is added when Whisper reply mode is active.
const WhisperPrompt = "The user wants a discreet reply: answer in one short sentence."

// Persona describes a conversational style preset for an assistant or cloud provider.
type Persona struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Instruction string `json:"instruction"`
}

// Personas lists all built-in conversational style presets.
var Personas = []Persona{
	{ID: "standard", Label: "Standard", Instruction: ""},
	{ID: "friendly", Label: "Friendly", Instruction: "Be warm, upbeat, and approachable."},
	{ID: "concise", Label: "Concise", Instruction: "Be direct and brief. Skip filler and get straight to the point."},
	{ID: "technical", Label: "Technical", Instruction: "Be precise and technical. Use accurate terms and explain mechanisms clearly."},
	{ID: "creative", Label: "Creative", Instruction: "Be imaginative and expressive with vivid examples."},
	{ID: "professional", Label: "Professional", Instruction: "Be calm, clear, and businesslike."},
	{ID: "custom", Label: "My own", Instruction: ""},
}

// PersonaPrompt returns the system instruction for a persona ID and optional custom text.
func PersonaPrompt(id, custom string) string {
	if id == "custom" {
		s := strings.TrimSpace(custom)
		if len([]rune(s)) > 1500 {
			s = string([]rune(s)[:1500])
		}
		return s
	}
	for _, p := range Personas {
		if p.ID == id {
			return p.Instruction
		}
	}
	return ""
}

// RouteKind describes the outcome of smart routing.
const (
	RouteLocal    = "local"
	RouteCloud    = "cloud"
	RouteEveryone = "everyone"
	RouteNobody   = "nobody"
)

// Route is the deterministic, explainable routing decision for a question.
type Route struct {
	Kind     string `json:"kind"`     // local, cloud, everyone, nobody
	Target   string `json:"target"`   // "" for local default/everyone/nobody, or provider ID ("claude", "chatgpt", "gemini")
	Label    string `json:"label"`    // human-friendly name ("CoffeeTalk", "Claude", ...)
	Reason   string `json:"reason"`   // plain-language explanation shown to the user
	Fallback bool   `json:"fallback"` // true when falling back to local CoffeeTalk from an unavailable cloud choice
}

// RouteSituation describes what is currently available when routing a question.
type RouteSituation struct {
	Preferred   string   // "" (choose for me), "local", or a cloud provider ID
	HasLocal    bool     // whether at least one local CoffeeTalk model is installed
	ReadyCloud  []string // configured cloud provider IDs
	Online      bool     // assumed true on server unless explicitly offline
	PrivateOnly bool     // Private Mode: never send anything to a cloud provider
	OverBudget  bool     // monthly cloud spending/question limit reached
}

var (
	privateTrigger = regexp.MustCompile(`^(?:privately|locally|offline)\b|\b(?:privately|locally|offline)$`)
	compareTrigger = regexp.MustCompile(`^(?:compare answers|what does everyone think|what do (?:they|you) all think|get a second opinion)\b`)
	nonWordRe      = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

func normalizeQuery(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), "'", "")
	s = strings.ReplaceAll(s, "’", "")
	s = nonWordRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// WantsPrivate reports whether the question explicitly asks for a private/local/offline answer.
func WantsPrivate(question string) bool {
	return privateTrigger.MatchString(normalizeQuery(question))
}

// ChooseRoute picks who should answer a question using fixed, explainable rules.
// It never falls back from a private or local choice to a cloud company.
func ChooseRoute(question string, now RouteSituation) Route {
	norm := normalizeQuery(question)
	if now.PrivateOnly || privateTrigger.MatchString(norm) {
		if now.HasLocal {
			reason := "You asked for a private answer"
			if now.PrivateOnly {
				reason = "Private mode is on"
			}
			return Route{Kind: RouteLocal, Label: "CoffeeTalk", Reason: reason}
		}
		return Route{Kind: RouteNobody, Reason: "No local model is installed, and this question should stay private, so nobody was asked."}
	}

	readyCount := len(now.ReadyCloud)
	if now.HasLocal {
		readyCount++
	}
	if compareTrigger.MatchString(norm) && readyCount > 1 && now.Online && !now.OverBudget {
		return Route{Kind: RouteEveryone, Label: "Roundtable", Reason: "You asked to compare answers"}
	}
	if readyCount == 0 {
		return Route{Kind: RouteNobody, Reason: "No model or cloud provider is set up yet."}
	}
	if now.Preferred == "local" {
		if now.HasLocal {
			return Route{Kind: RouteLocal, Label: "CoffeeTalk", Reason: "Your choice for voice questions"}
		}
		return Route{Kind: RouteNobody, Reason: "You chose local CoffeeTalk for questions, but no local model is installed."}
	}

	var trouble string
	switch {
	case !now.Online:
		trouble = "There's no internet connection"
	case now.OverBudget:
		trouble = "This month's cloud limit was reached"
	}

	chosenCloud := ""
	if now.Preferred != "" && containsStr(now.ReadyCloud, now.Preferred) {
		chosenCloud = now.Preferred
	} else if now.Preferred == "" && !now.HasLocal && len(now.ReadyCloud) > 0 {
		chosenCloud = now.ReadyCloud[0]
	}

	switch {
	case chosenCloud != "" && trouble == "":
		reason := "Your choice for questions"
		if now.Preferred == "" {
			reason = "The only kind of assistant that's set up"
		}
		return Route{Kind: RouteCloud, Target: chosenCloud, Label: ProviderName(chosenCloud), Reason: reason}
	case now.HasLocal && now.Preferred == "":
		return Route{Kind: RouteLocal, Label: "CoffeeTalk", Reason: "Private and free"}
	case now.HasLocal:
		why := trouble
		if why == "" {
			why = ProviderName(now.Preferred) + " isn't set up"
		}
		return Route{Kind: RouteLocal, Label: "CoffeeTalk", Reason: why, Fallback: true}
	default:
		why := trouble
		if why == "" {
			why = ProviderName(now.Preferred) + " isn't set up"
		}
		return Route{Kind: RouteNobody, Reason: why + ", and no local model is installed to step in."}
	}
}

func containsStr(list []string, target string) bool {
	for _, x := range list {
		if x == target {
			return true
		}
	}
	return false
}

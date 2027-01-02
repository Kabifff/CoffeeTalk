// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package cloud

import (
	"fmt"
	"math"
	"time"
)

// Price is what the user pays per million tokens in USD.
// CoffeeTalk never hardcodes prices because they change and vary across models.
type Price struct {
	Input  float64 `json:"input"`
	Output float64 `json:"output"`
}

// Use holds one provider's counts in one calendar month. Counts only — never questions or answers.
type Use struct {
	Requests   int   `json:"requests"`
	Failed     int   `json:"failed"`
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	Unreported int   `json:"unreported"`
}

// Answered returns how many requests produced an answer.
func (u Use) Answered() int {
	if u.Requests <= u.Failed {
		return 0
	}
	return u.Requests - u.Failed
}

// Limits holds monthly caps across all paid cloud providers. Zero means no limit.
type Limits struct {
	Requests int     `json:"requests"`
	Dollars  float64 `json:"dollars"`
}

// UsageMonth tracks monthly usage across providers for one calendar month ("YYYY-MM").
type UsageMonth struct {
	Month string         `json:"month"`
	Uses  map[string]Use `json:"uses"`
}

// CurrentMonth returns the UTC/local YYYY-MM key for t.
func CurrentMonth(t time.Time) string {
	return t.Format("2006-01")
}

// NewUsageMonth returns an empty usage ledger for month.
func NewUsageMonth(month string) UsageMonth {
	return UsageMonth{Month: month, Uses: map[string]Use{}}
}

// ForMonth returns u if it matches month, or a fresh UsageMonth if the month has rolled over.
func (u UsageMonth) ForMonth(month string) UsageMonth {
	if u.Month != month || u.Uses == nil {
		return NewUsageMonth(month)
	}
	return u
}

// Started increments the request counter before a call is sent so parallel requests cannot slip past limits.
func (u UsageMonth) Started(provider string) UsageMonth {
	out := u.clone()
	cur := out.Uses[provider]
	cur.Requests++
	out.Uses[provider] = cur
	return out
}

// Finished records token counts and whether the request succeeded.
func (u UsageMonth) Finished(provider string, tokens *Tokens, answered bool) UsageMonth {
	out := u.clone()
	cur := out.Uses[provider]
	if !answered {
		cur.Failed++
	}
	if tokens != nil {
		if tokens.Input != nil {
			cur.Input += *tokens.Input
		}
		if tokens.Output != nil {
			cur.Output += *tokens.Output
		}
	}
	if answered && (tokens == nil || tokens.Input == nil || tokens.Output == nil) {
		cur.Unreported++
	}
	out.Uses[provider] = cur
	return out
}

func (u UsageMonth) clone() UsageMonth {
	m := make(map[string]Use, len(u.Uses))
	for k, v := range u.Uses {
		m[k] = v
	}
	return UsageMonth{Month: u.Month, Uses: m}
}

// PaidRequests sums requests across all paid providers.
func (u UsageMonth) PaidRequests() int {
	total := 0
	for _, p := range Providers {
		total += u.Uses[p].Requests
	}
	return total
}

// UnreportedTotal sums answered paid requests whose provider did not report token counts.
func (u UsageMonth) UnreportedTotal() int {
	total := 0
	for _, p := range Providers {
		total += u.Uses[p].Unreported
	}
	return total
}

// LocalUse returns the free local CoffeeTalk usage counters for the month (never counted toward paid limits).
func (u UsageMonth) LocalUse() Use {
	return u.Uses["local"]
}

// TokenCost returns the USD cost for token counts at price.
func TokenCost(in, out int64, price Price) float64 {
	return (float64(in)*price.Input + float64(out)*price.Output) / 1_000_000.0
}

// KnownCost sums estimated USD cost across paid providers that have a price entered.
func (u UsageMonth) KnownCost(prices map[string]Price) float64 {
	total := 0.0
	for _, p := range Providers {
		use := u.Uses[p]
		if use.Requests == 0 {
			continue
		}
		pr, ok := prices[p]
		if !ok || (pr.Input <= 0 && pr.Output <= 0) {
			continue
		}
		total += TokenCost(use.Input, use.Output, pr)
	}
	return total
}

// EstimatedCost returns the total USD cost if every used paid provider has pricing configured,
// or ok=false if at least one used paid provider is missing prices.
func (u UsageMonth) EstimatedCost(prices map[string]Price) (cost float64, ok bool) {
	total := 0.0
	for _, p := range Providers {
		use := u.Uses[p]
		if use.Requests == 0 {
			continue
		}
		pr, exists := prices[p]
		if !exists || (pr.Input <= 0 && pr.Output <= 0) {
			return 0, false
		}
		total += TokenCost(use.Input, use.Output, pr)
	}
	return total, true
}

// Refusal returns a plain-language explanation if another paid cloud request is blocked by limits, or "".
func (u UsageMonth) Refusal(limits Limits, prices map[string]Price) string {
	if limits.Requests > 0 && u.PaidRequests() >= limits.Requests {
		return fmt.Sprintf("You've reached your limit of %d cloud questions this month. Raise it in Settings to go on.", limits.Requests)
	}
	if limits.Dollars > 0 && u.KnownCost(prices) >= limits.Dollars {
		return fmt.Sprintf("You've reached your estimated spending limit of %s this month. Raise it in Settings to go on.", FormatDollars(limits.Dollars))
	}
	return ""
}

// NearLimit reports whether usage has reached 80% of either configured monthly limit.
func (u UsageMonth) NearLimit(limits Limits, prices map[string]Price) bool {
	if limits.Requests > 0 && float64(u.PaidRequests()) >= float64(limits.Requests)*0.8 {
		return true
	}
	if limits.Dollars > 0 && u.KnownCost(prices) >= limits.Dollars*0.8 {
		return true
	}
	return false
}

// FormatDollars formats an estimated USD amount cleanly ($0.0042 under $0.10, $1.25 otherwise).
func FormatDollars(amount float64) string {
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 {
		amount = 0
	}
	if amount < 0.1 {
		return fmt.Sprintf("$%.4f", amount)
	}
	return fmt.Sprintf("$%.2f", amount)
}

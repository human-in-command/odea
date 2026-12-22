package domain

// Comparison of models by launch level (#836). The unit is the launch: a
// session Odea started and every session its handoffs led to, counted once for
// the model and the level that started the work. Facts only: rows are ordered
// by level, model and plan, never by a result.

import (
	"slices"
	"sort"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// UsageModelsMinLaunches is the number of launches under which a row shows its
// count and no median.
const UsageModelsMinLaunches = 5

// UsageCreditCauses are the causes of an emergency switch that mean the
// subscription ran out of credit.
func UsageCreditCauses() []string {
	return []string{string(UnavailableCauseExhausted), string(UnavailableCauseTurnCut)}
}

// UsageChainSession is the durable end state of one session of a handoff chain.
type UsageChainSession struct {
	ID        int64
	StartedAt time.Time
	EndedAt   *time.Time
	// HandoffOpen is true while a handoff of the session is neither done nor abandoned.
	HandoffOpen bool
	// CreditSwitched is true when an emergency switch left it for lack of credit.
	CreditSwitched bool
	// TurnFailure is the kind of the failed turn it is still on, empty when none.
	TurnFailure apiv3.TurnFailureKind
	// Stuck is true when a session_stuck incident was raised on it.
	Stuck bool
}

// UsageChainEdge is one done handoff, warm hibernations included: a woken
// session continues the launch, it is not a new one.
type UsageChainEdge struct {
	PredecessorID int64
	SuccessorID   int64
	Trigger       HandoffTrigger
}

// UsagePlanWindow is the quota window the shares of one paid plan are measured on.
type UsagePlanWindow struct {
	Window       string
	Scope        string
	MeasureCount int
}

// UsageModelsInput is everything the comparison reads. Items are the rows of
// the sessions list for the period, so a launch shows the same figures.
type UsageModelsInput struct {
	Since time.Time
	Items []apiv3.UsageSessionItem
	// Launched marks the sessions Odea started itself.
	Launched map[int64]bool
	Chain    []UsageChainSession
	Edges    []UsageChainEdge
	Plans    map[int64]UsagePlanWindow
}

type usageLaunch struct {
	row         apiv3.UsageModelRow
	share       float64
	margin      *float64
	requests    *int64
	duration    float64
	handoffs    int
	ranOut      bool
	hadIncident bool
}

type usageLaunchKey struct {
	level, model string
	tier         apiv3.BillingTier
	account      int64
}

type usageLaunchVerdict int

const (
	usageLaunchIgnored usageLaunchVerdict = iota
	usageLaunchPaid
	usageLaunchUnshared
	usageLaunchUnknownShare
	usageLaunchMixedPlans
)

// BuildUsageModels groups the finished launches of the period by launch level
// and model. The caller fills Since, Until and leaves the rest to it.
func BuildUsageModels(in UsageModelsInput) apiv3.UsageModelsResponse {
	out := apiv3.UsageModelsResponse{MinLaunches: UsageModelsMinLaunches}
	items := make(map[int64]apiv3.UsageSessionItem, len(in.Items))
	for _, it := range in.Items {
		items[it.ID] = it
	}
	paid := map[usageLaunchKey][]usageLaunch{}
	unshared := map[usageLaunchKey][]usageLaunch{}
	for _, chain := range usageChains(in.Chain, in.Edges) {
		launch, verdict := buildUsageLaunch(in, items, chain)
		switch verdict {
		case usageLaunchPaid:
			k := usageLaunchKeyOf(launch.row)
			paid[k] = append(paid[k], launch)
		case usageLaunchUnshared:
			k := usageLaunchKeyOf(launch.row)
			unshared[k] = append(unshared[k], launch)
		case usageLaunchUnknownShare:
			out.UnknownShare++
		case usageLaunchMixedPlans:
			out.MixedPlans++
		case usageLaunchIgnored:
		}
	}
	out.Paid = usageModelRows(paid, true)
	out.Unshared = usageModelRows(unshared, false)
	return out
}

type usageChain struct {
	root     UsageChainSession
	sessions []UsageChainSession
	handoffs int
}

// usageChains splits the sessions into the groups the handoffs link. The root
// is the earliest session nothing handed off to.
func usageChains(sessions []UsageChainSession, edges []UsageChainEdge) []usageChain {
	parent := make(map[int64]int64, len(sessions))
	for _, s := range sessions {
		parent[s.ID] = s.ID
	}
	var find func(int64) int64
	find = func(id int64) int64 {
		if parent[id] != id {
			parent[id] = find(parent[id])
		}
		return parent[id]
	}
	succeeded := map[int64]bool{}
	for _, e := range edges {
		_, fromOK := parent[e.PredecessorID]
		_, toOK := parent[e.SuccessorID]
		if !fromOK || !toOK {
			continue
		}
		succeeded[e.SuccessorID] = true
		parent[find(e.PredecessorID)] = find(e.SuccessorID)
	}
	grouped := map[int64]*usageChain{}
	for _, s := range sessions {
		key := find(s.ID)
		c := grouped[key]
		if c == nil {
			c = &usageChain{}
			grouped[key] = c
		}
		c.sessions = append(c.sessions, s)
		if !succeeded[s.ID] && (c.root.ID == 0 || s.StartedAt.Before(c.root.StartedAt)) {
			c.root = s
		}
	}
	for _, e := range edges {
		if _, ok := parent[e.PredecessorID]; ok && e.Trigger != HandoffTriggerHibernate {
			if c := grouped[find(e.PredecessorID)]; c != nil {
				c.handoffs++
			}
		}
	}
	out := make([]usageChain, 0, len(grouped))
	for _, c := range grouped {
		out = append(out, *c)
	}
	return out
}

// buildUsageLaunch turns one chain into a launch. A launch that started before
// the period is ignored: only part of its share would be inside it.
func buildUsageLaunch(in UsageModelsInput, items map[int64]apiv3.UsageSessionItem, chain usageChain) (usageLaunch, usageLaunchVerdict) {
	var l usageLaunch
	root := chain.root
	if root.ID == 0 || !in.Launched[root.ID] || root.StartedAt.Before(in.Since) {
		return l, usageLaunchIgnored
	}
	end := root.StartedAt
	for _, s := range chain.sessions {
		if s.EndedAt == nil || s.HandoffOpen {
			return l, usageLaunchIgnored
		}
		if s.EndedAt.After(end) {
			end = *s.EndedAt
		}
		l.ranOut = l.ranOut || s.CreditSwitched || s.TurnFailure == apiv3.TurnFailureQuota
		l.hadIncident = l.hadIncident || s.Stuck || (s.TurnFailure != "" && s.TurnFailure != apiv3.TurnFailureQuota)
	}
	first, ok := items[root.ID]
	if !ok || first.BillingTier == nil || first.Model == nil || strings.TrimSpace(*first.Model) == "" {
		return l, usageLaunchUnknownShare
	}
	l.duration = end.Sub(root.StartedAt).Seconds()
	l.handoffs = chain.handoffs
	l.row = apiv3.UsageModelRow{
		Level:       first.Level,
		Model:       strings.TrimSpace(*first.Model),
		BillingTier: *first.BillingTier,
		Provider:    first.Provider,
	}
	l.requests = usageChainRequests(items, chain)
	switch *first.BillingTier {
	case apiv3.BillingTierFree, apiv3.BillingTierLocal:
		return l, usageChainTierVerdict(items, chain)
	case apiv3.BillingTierPaid:
		return usagePaidLaunch(in, items, chain, l, first)
	}
	return l, usageLaunchUnknownShare
}

// usageChainTierVerdict keeps a free or local launch only when none of its
// sessions drew on a paid plan.
func usageChainTierVerdict(items map[int64]apiv3.UsageSessionItem, chain usageChain) usageLaunchVerdict {
	for _, s := range chain.sessions {
		it, ok := items[s.ID]
		if !ok || it.BillingTier == nil {
			return usageLaunchUnknownShare
		}
		if *it.BillingTier == apiv3.BillingTierPaid {
			return usageLaunchMixedPlans
		}
	}
	return usageLaunchUnshared
}

// usagePaidLaunch sums the shares and margins of a chain that stayed on one plan.
func usagePaidLaunch(in UsageModelsInput, items map[int64]apiv3.UsageSessionItem, chain usageChain, l usageLaunch, first apiv3.UsageSessionItem) (usageLaunch, usageLaunchVerdict) {
	if first.ToolAccountID == nil {
		return l, usageLaunchUnknownShare
	}
	account := *first.ToolAccountID
	margin, marginKnown := 0.0, true
	for _, s := range chain.sessions {
		it, ok := items[s.ID]
		if !ok {
			return l, usageLaunchUnknownShare
		}
		if it.ToolAccountID == nil || *it.ToolAccountID != account || it.BillingTier == nil || *it.BillingTier != apiv3.BillingTierPaid {
			return l, usageLaunchMixedPlans
		}
		if it.QuotaSharePct == nil {
			return l, usageLaunchUnknownShare
		}
		l.share += *it.QuotaSharePct
		if it.QuotaErrorMarginPct == nil {
			marginKnown = false
		} else {
			margin += *it.QuotaErrorMarginPct
		}
	}
	plan, ok := in.Plans[account]
	if !ok {
		return l, usageLaunchUnknownShare
	}
	if marginKnown {
		l.margin = &margin
	}
	count := plan.MeasureCount
	l.row.ToolAccountID, l.row.AccountLabel = &account, first.AccountLabel
	l.row.Window, l.row.Scope, l.row.MeasureCount = &plan.Window, &plan.Scope, &count
	return l, usageLaunchPaid
}

// usageChainRequests is nil as soon as one session did not report its requests
// in full.
func usageChainRequests(items map[int64]apiv3.UsageSessionItem, chain usageChain) *int64 {
	var total int64
	for _, s := range chain.sessions {
		it, ok := items[s.ID]
		if !ok || it.Measures.Calls == nil || it.Measures.CallsPartial {
			return nil
		}
		total += *it.Measures.Calls
	}
	return &total
}

func usageLaunchKeyOf(row apiv3.UsageModelRow) usageLaunchKey {
	k := usageLaunchKey{model: row.Model, tier: row.BillingTier}
	if row.Level != nil {
		k.level = string(*row.Level)
	}
	if row.ToolAccountID != nil {
		k.account = *row.ToolAccountID
	}
	return k
}

func usageModelRows(groups map[usageLaunchKey][]usageLaunch, shared bool) []apiv3.UsageModelRow {
	keys := make([]usageLaunchKey, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	levels := apiv3.AllCognitiveLevels()
	rank := func(level string) int {
		if i := slices.Index(levels, apiv3.CognitiveLevel(level)); i >= 0 {
			return i
		}
		return len(levels)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.level != b.level {
			return rank(a.level) < rank(b.level)
		}
		if a.model != b.model {
			return a.model < b.model
		}
		if a.account != b.account {
			return a.account < b.account
		}
		return a.tier < b.tier
	})
	rows := make([]apiv3.UsageModelRow, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, usageModelRow(groups[k], shared))
	}
	return rows
}

func usageModelRow(launches []usageLaunch, shared bool) apiv3.UsageModelRow {
	row := launches[0].row
	row.Launches = len(launches)
	for _, l := range launches {
		if l.ranOut {
			row.RanOut++
		}
		if l.hadIncident {
			row.Incidents++
		}
	}
	if row.Launches < UsageModelsMinLaunches {
		return row
	}
	row.Enough = true
	var durations, requests []float64
	var handoffs int
	for _, l := range launches {
		durations = append(durations, l.duration)
		handoffs += l.handoffs
		if l.requests != nil {
			requests = append(requests, float64(*l.requests))
		}
	}
	row.MedianDurationS = usageMedian(durations)
	// Requests nobody reported for some launches would bias the median.
	if len(requests) == len(launches) {
		row.MedianRequests = usageMedian(requests)
	}
	average := Round2(float64(handoffs) / float64(len(launches)))
	row.AverageHandoffs = &average
	if shared {
		row.MedianSharePct, row.MedianMarginPct = usageMedianShare(launches)
	}
	return row
}

// usageMedianShare returns the median share with the margin of the launch or
// launches that make it, nil when one of those margins is unknown.
func usageMedianShare(launches []usageLaunch) (share, margin *float64) {
	sorted := slices.Clone(launches)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].share < sorted[j].share })
	low, high := sorted[(len(sorted)-1)/2], sorted[len(sorted)/2]
	s := Round2((low.share + high.share) / 2)
	if low.margin == nil || high.margin == nil {
		return &s, nil
	}
	m := Round2((*low.margin + *high.margin) / 2)
	return &s, &m
}

func usageMedian(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	m := Round2((sorted[(len(sorted)-1)/2] + sorted[len(sorted)/2]) / 2)
	return &m
}

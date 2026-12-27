package domain

import (
	"cmp"
	"slices"
	"strings"
)

func AccountQuotaPools(accountType, provider string) []string {
	switch strings.ToLower(strings.TrimSpace(accountType)) {
	case AccountTypeAPI, AccountTypeLocal:
		return nil
	}
	spec, ok := ActiveModelCatalog().Provider(strings.ToLower(strings.TrimSpace(provider)))
	if !ok {
		return nil
	}
	return slices.Clone(spec.IndependentQuotaPools)
}

func AccountQuotaKeys(accountType, provider string) []string {
	if pools := AccountQuotaPools(accountType, provider); len(pools) > 0 {
		return pools
	}
	return []string{""}
}

func AccountModelQuotaPool(accountType, provider, tool, modelID string) ModelQuotaPool {
	pool := ResolveModelQuotaPool(provider, tool, modelID)
	if pool.QuotaKey != "" && !slices.Contains(AccountQuotaPools(accountType, provider), pool.QuotaKey) {
		return ModelQuotaPool{}
	}
	return pool
}

func WindowQuotaPool(accountType, provider, scope string) ModelQuotaPool {
	key := NormalizeAllowanceQuotaKey(scope)
	if slices.Contains(AccountQuotaPools(accountType, provider), key) {
		return ModelQuotaPool{QuotaKey: key}
	}
	return ModelQuotaPool{Sublimit: key}
}

func QuotaKeyPosition(keys []string, key string) int {
	if i := slices.Index(keys, key); i >= 0 {
		return i
	}
	if key == "" {
		return -1
	}
	return len(keys)
}

func QuotaWindowsAsDeclared(windows []QuotaWindow, accountType, provider string) []QuotaWindow {
	keys := AccountQuotaKeys(accountType, provider)
	position := func(window QuotaWindow) int {
		return QuotaKeyPosition(keys, WindowQuotaPool(accountType, provider, window.Scope).QuotaKey)
	}
	out := slices.Clone(windows)
	slices.SortStableFunc(out, func(left, right QuotaWindow) int {
		return cmp.Or(cmp.Compare(position(left), position(right)),
			cmp.Compare(left.Scope, right.Scope), cmp.Compare(left.WindowName, right.WindowName))
	})
	return out
}

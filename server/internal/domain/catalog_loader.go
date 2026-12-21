package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"sync"
	"sync/atomic"

	"odea/server/models"
)

type catalogProvidersFile struct {
	SchemaVersion int                     `json:"schema_version"`
	Providers     map[string]ProviderSpec `json:"providers"`
}

type catalogToolsFile struct {
	SchemaVersion int                 `json:"schema_version"`
	Tools         map[string]ToolSpec `json:"tools"`
}

type catalogFamiliesFile struct {
	SchemaVersion     int                          `json:"schema_version"`
	CanonicalPrefixes []string                     `json:"canonical_prefixes,omitempty"`
	WindowSuffixes    map[string]ContextWindowSpec `json:"window_suffixes,omitempty"`
	Families          []ModelFamilySpec            `json:"families"`
}

type catalogModelsFile struct {
	SchemaVersion  int                  `json:"schema_version"`
	PricingUpdated string               `json:"pricing_updated,omitempty"`
	Models         map[string]ModelSpec `json:"models"`
}

type catalogRawBundle struct {
	pricingUpdated    string
	providers         map[string]ProviderSpec
	tools             map[string]ToolSpec
	canonicalPrefixes []string
	windowSuffixes    map[string]ContextWindowSpec
	families          []ModelFamilySpec
	models            map[string]ModelSpec
}

type catalogOverrides struct {
	providers *catalogProvidersFile
	tools     *catalogToolsFile
	families  *catalogFamiliesFile
	models    *catalogModelsFile
}

var (
	shippedCatalogOnce sync.Once
	shippedCatalogVal  *ModelCatalog
	shippedBundleOnce  sync.Once
	shippedBundleVal   catalogRawBundle
	activeCatalog      atomic.Pointer[ModelCatalog]
)

// ShippedModelCatalog returns the immutable model catalog embedded in the binary.
func ShippedModelCatalog() *ModelCatalog {
	shippedCatalogOnce.Do(func() {
		cat, err := loadModelCatalogFromBundles(mustShippedBundle(), catalogOverrides{})
		if err != nil {
			panic(fmt.Sprintf("shipped model catalog: %v", err))
		}
		shippedCatalogVal = cat
	})
	return shippedCatalogVal
}

// ActiveModelCatalog returns the active immutable catalog snapshot (shipped defaults
// or shipped defaults merged with instance overrides).
func ActiveModelCatalog() *ModelCatalog {
	if c := activeCatalog.Load(); c != nil {
		return c
	}
	return ShippedModelCatalog()
}

func mustShippedBundle() catalogRawBundle {
	shippedBundleOnce.Do(func() {
		b, err := readShippedBundle(models.FS)
		if err != nil {
			panic(fmt.Sprintf("shipped model catalog: %v", err))
		}
		shippedBundleVal = b
	})
	return shippedBundleVal
}

func readShippedBundle(fsys fs.FS) (catalogRawBundle, error) {
	var pf catalogProvidersFile
	if err := readCatalogJSONFile(fsys, "catalog/providers.json", &pf); err != nil {
		return catalogRawBundle{}, err
	}
	if err := validateProvidersFile(pf); err != nil {
		return catalogRawBundle{}, fmt.Errorf("catalog/providers.json: %w", err)
	}
	var tf catalogToolsFile
	if err := readCatalogJSONFile(fsys, "catalog/tools.json", &tf); err != nil {
		return catalogRawBundle{}, err
	}
	if err := validateToolsFile(tf); err != nil {
		return catalogRawBundle{}, fmt.Errorf("catalog/tools.json: %w", err)
	}
	var ff catalogFamiliesFile
	if err := readCatalogJSONFile(fsys, "catalog/families.json", &ff); err != nil {
		return catalogRawBundle{}, err
	}
	if err := validateFamiliesFile(ff); err != nil {
		return catalogRawBundle{}, fmt.Errorf("catalog/families.json: %w", err)
	}
	var mf catalogModelsFile
	if err := readCatalogJSONFile(fsys, "catalog/models.json", &mf); err != nil {
		return catalogRawBundle{}, err
	}
	if err := validateModelsFile(mf); err != nil {
		return catalogRawBundle{}, fmt.Errorf("catalog/models.json: %w", err)
	}
	return catalogRawBundle{
		pricingUpdated:    strings.TrimSpace(mf.PricingUpdated),
		providers:         pf.Providers,
		tools:             tf.Tools,
		canonicalPrefixes: ff.CanonicalPrefixes,
		windowSuffixes:    normalizeWindowSuffixes(ff.WindowSuffixes),
		families:          ff.Families,
		models:            mf.Models,
	}, nil
}

// LoadInstanceCatalog loads optional catalog/*.json override files from fsys,
// merges valid files over shipped defaults, and activates the resulting snapshot.
// Invalid files are ignored whole and reported in the returned errors.
func LoadInstanceCatalog(fsys fs.FS) []error {
	cat, problems := LoadModelCatalogFromFS(fsys)
	activeCatalog.Store(cat)
	return problems
}

// LoadModelCatalogFromFS loads and merges optional catalog/*.json override files
// from fsys over the shipped catalog without mutating global active state.
func LoadModelCatalogFromFS(fsys fs.FS) (*ModelCatalog, []error) {
	shipped := ShippedModelCatalog()
	if fsys == nil {
		return shipped, nil
	}
	if _, err := fs.Stat(fsys, "."); err != nil {
		return shipped, []error{err}
	}
	if _, err := fs.Stat(fsys, "catalog"); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return shipped, nil
		}
		return shipped, []error{err}
	}
	ov, problems := readInstanceOverrides(fsys)
	if !ov.any() {
		return shipped, problems
	}
	return applyOverridesWithFallback(shipped, mustShippedBundle(), ov, problems)
}

func (o catalogOverrides) any() bool {
	return o.providers != nil || o.tools != nil || o.families != nil || o.models != nil
}

func readInstanceOverrides(fsys fs.FS) (catalogOverrides, []error) {
	var ov catalogOverrides
	var problems []error
	if p, err := readOptionalCatalogFile[catalogProvidersFile](fsys, "catalog/providers.json", validateProvidersFile); err != nil {
		problems = append(problems, err)
	} else {
		ov.providers = p
	}
	if t, err := readOptionalCatalogFile[catalogToolsFile](fsys, "catalog/tools.json", validateToolsFile); err != nil {
		problems = append(problems, err)
	} else {
		ov.tools = t
	}
	if f, err := readOptionalCatalogFile[catalogFamiliesFile](fsys, "catalog/families.json", validateFamiliesFile); err != nil {
		problems = append(problems, err)
	} else {
		ov.families = f
	}
	if m, err := readOptionalCatalogFile[catalogModelsFile](fsys, "catalog/models.json", validateModelsFile); err != nil {
		problems = append(problems, err)
	} else {
		ov.models = m
	}
	return ov, problems
}

func applyOverridesWithFallback(shipped *ModelCatalog, base catalogRawBundle, ov catalogOverrides, problems []error) (*ModelCatalog, []error) {
	cat, err := loadModelCatalogFromBundles(base, ov)
	if err == nil {
		return cat, problems
	}
	// Try dropping override files from most-dependent to least-dependent so one
	// dangling override does not discard valid sibling override files.
	type dropStep struct {
		name string
		drop func(*catalogOverrides) bool
	}
	steps := []dropStep{
		{"catalog/models.json", func(o *catalogOverrides) bool { had := o.models != nil; o.models = nil; return had }},
		{"catalog/families.json", func(o *catalogOverrides) bool { had := o.families != nil; o.families = nil; return had }},
		{"catalog/tools.json", func(o *catalogOverrides) bool { had := o.tools != nil; o.tools = nil; return had }},
		{"catalog/providers.json", func(o *catalogOverrides) bool { had := o.providers != nil; o.providers = nil; return had }},
	}
	for _, s := range steps {
		if !s.drop(&ov) {
			continue
		}
		problems = append(problems, fmt.Errorf("%s: %w", s.name, err))
		if !ov.any() {
			return shipped, problems
		}
		if cat, retryErr := loadModelCatalogFromBundles(base, ov); retryErr == nil {
			return cat, problems
		} else {
			err = retryErr
		}
	}
	return shipped, problems
}

func readOptionalCatalogFile[T any](fsys fs.FS, path string, validate func(T) error) (*T, error) {
	raw, err := fs.ReadFile(fsys, path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var doc T
	if err := decodeStrictCatalogJSON(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := validate(doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &doc, nil
}

func readCatalogJSONFile(fsys fs.FS, path string, dst any) error {
	raw, err := fs.ReadFile(fsys, path)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := decodeStrictCatalogJSON(raw, dst); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func decodeStrictCatalogJSON(raw []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("unexpected trailing JSON token")
	}
	return nil
}

func loadModelCatalogFromBundles(base catalogRawBundle, ov catalogOverrides) (*ModelCatalog, error) {
	merged := cloneBundle(base)
	mergeProviders(&merged, ov.providers)
	mergeTools(&merged, ov.tools)
	mergeFamilies(&merged, ov.families)
	mergeModels(&merged, ov.models)
	pruneDisabled(&merged)
	return compileAndValidateCatalog(merged)
}

func cloneBundle(b catalogRawBundle) catalogRawBundle {
	out := catalogRawBundle{
		pricingUpdated:    b.pricingUpdated,
		providers:         make(map[string]ProviderSpec, len(b.providers)),
		tools:             make(map[string]ToolSpec, len(b.tools)),
		canonicalPrefixes: append([]string(nil), b.canonicalPrefixes...),
		windowSuffixes:    make(map[string]ContextWindowSpec, len(b.windowSuffixes)),
		families:          append([]ModelFamilySpec(nil), b.families...),
		models:            make(map[string]ModelSpec, len(b.models)),
	}
	for k, v := range b.providers {
		out.providers[k] = v
	}
	for k, v := range b.tools {
		out.tools[k] = v
	}
	for k, v := range b.windowSuffixes {
		out.windowSuffixes[k] = v
	}
	for k, v := range b.models {
		out.models[k] = v
	}
	return out
}

func mergeProviders(dst *catalogRawBundle, pf *catalogProvidersFile) {
	if pf == nil {
		return
	}
	for rawKey, spec := range pf.Providers {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		if spec.Disabled {
			delete(dst.providers, key)
			continue
		}
		dst.providers[key] = spec
	}
}

func mergeTools(dst *catalogRawBundle, tf *catalogToolsFile) {
	if tf == nil {
		return
	}
	for rawKey, spec := range tf.Tools {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		if spec.Disabled {
			delete(dst.tools, key)
			continue
		}
		dst.tools[key] = spec
	}
}

func mergeFamilies(dst *catalogRawBundle, ff *catalogFamiliesFile) {
	if ff == nil {
		return
	}
	if len(ff.CanonicalPrefixes) > 0 {
		dst.canonicalPrefixes = mergeUniquePrefixes(ff.CanonicalPrefixes, dst.canonicalPrefixes)
	}
	for rawKey, cw := range ff.WindowSuffixes {
		if key := strings.ToLower(strings.TrimSpace(rawKey)); key != "" {
			dst.windowSuffixes[key] = cw
		}
	}
	idxByID := make(map[string]int, len(dst.families))
	for i, fam := range dst.families {
		idxByID[fam.ID] = i
	}
	var prepended []ModelFamilySpec
	for _, fam := range ff.Families {
		if i, exists := idxByID[fam.ID]; exists {
			dst.families[i] = fam
		} else if !fam.Disabled {
			prepended = append(prepended, fam)
		}
	}
	if len(prepended) > 0 {
		dst.families = append(prepended, dst.families...)
	}
}

func mergeModels(dst *catalogRawBundle, mf *catalogModelsFile) {
	if mf == nil {
		return
	}
	if upd := strings.TrimSpace(mf.PricingUpdated); upd != "" {
		dst.pricingUpdated = upd
	}
	for rawKey, spec := range mf.Models {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		if spec.Disabled {
			delete(dst.models, key)
			continue
		}
		dst.models[key] = spec
	}
}

func mergeUniquePrefixes(head, tail []string) []string {
	seen := make(map[string]bool, len(head)+len(tail))
	out := make([]string, 0, len(head)+len(tail))
	for _, list := range [][]string{head, tail} {
		for _, p := range list {
			norm := strings.ToLower(strings.TrimSpace(p))
			if norm == "" || seen[norm] {
				continue
			}
			seen[norm] = true
			out = append(out, norm)
		}
	}
	return out
}

func normalizeWindowSuffixes(in map[string]ContextWindowSpec) map[string]ContextWindowSpec {
	out := make(map[string]ContextWindowSpec, len(in))
	for rawKey, cw := range in {
		if key := strings.ToLower(strings.TrimSpace(rawKey)); key != "" {
			out[key] = cw
		}
	}
	return out
}

func pruneDisabled(b *catalogRawBundle) {
	kept := make([]ModelFamilySpec, 0, len(b.families))
	for _, fam := range b.families {
		if !fam.Disabled {
			kept = append(kept, fam)
		}
	}
	b.families = kept
}

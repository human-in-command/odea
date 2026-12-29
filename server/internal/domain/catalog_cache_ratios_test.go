package domain

import (
	"reflect"
	"testing"

	"odea/shared/apiv3"
)

func TestCacheRatiosOfNoPricingIsNil(t *testing.T) {
	t.Parallel()

	if got := CacheRatiosOf(nil); got != nil {
		t.Fatalf("no pricing: want nil, got %+v", got)
	}
}

func TestCacheRatiosOfZeroRatiosAreUnknown(t *testing.T) {
	t.Parallel()

	got := CacheRatiosOf([]ModelPricingSpec{{InputPerM: 1}})
	if got != nil {
		t.Fatalf("only zero ratios: want nil (unknown), got %+v", got)
	}
}

func TestCacheRatiosOfRangeOverModels(t *testing.T) {
	t.Parallel()

	got := CacheRatiosOf([]ModelPricingSpec{
		{CacheWrite5mRatio: 1.25, CacheWrite1hRatio: 2.0, CacheReadRatio: 0.1},
		{CacheWrite5mRatio: 1.0, CacheWrite1hRatio: 2.0, CacheReadRatio: 0.05},
	})
	want := &apiv3.CatalogCacheRatios{
		Write5m: &apiv3.CatalogRatioRange{Min: 1.0, Max: 1.25},
		Write1h: &apiv3.CatalogRatioRange{Min: 2.0, Max: 2.0},
		Read:    &apiv3.CatalogRatioRange{Min: 0.05, Max: 0.1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("range over models: got %+v, want %+v", got, want)
	}
}

func TestCacheRatiosOfIgnoresZeroOnOneModel(t *testing.T) {
	t.Parallel()

	got := CacheRatiosOf([]ModelPricingSpec{
		{CacheWrite5mRatio: 1.25, CacheReadRatio: 0.1},
		{CacheWrite5mRatio: 0, CacheReadRatio: 0.2},
	})
	if got.Write5m == nil || got.Write5m.Min != 1.25 || got.Write5m.Max != 1.25 {
		t.Fatalf("zero must not widen the 5m range: %+v", got.Write5m)
	}
	if got.Write1h != nil {
		t.Fatalf("1h ratio unknown everywhere: want nil, got %+v", got.Write1h)
	}
	if got.Read == nil || got.Read.Min != 0.1 || got.Read.Max != 0.2 {
		t.Fatalf("read range: %+v", got.Read)
	}
}

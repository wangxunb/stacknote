package api

import (
	"net/http/httptest"
	"testing"

	"stacknote/internal/model"
)

func TestValidateTocItems(t *testing.T) {
	recorder := httptest.NewRecorder()
	if items, ok := validateTocItems(recorder, nil); !ok || items != nil {
		t.Fatal("nil toc_items must mean 'keep existing' and be accepted")
	}
	recorder = httptest.NewRecorder()
	if _, ok := validateTocItems(recorder, []model.TocItem{{Index: -1, Level: 1}}); ok {
		t.Fatal("negative index must be rejected")
	}
	recorder = httptest.NewRecorder()
	if _, ok := validateTocItems(recorder, []model.TocItem{{Index: 0, Level: 3}}); ok {
		t.Fatal("level 3 must be rejected")
	}
	recorder = httptest.NewRecorder()
	items, ok := validateTocItems(recorder, []model.TocItem{
		{Index: 0, Level: 1}, {Index: 1, Level: 2}, {Index: 1, Level: 0},
	})
	if !ok || len(items) != 2 {
		t.Fatalf("duplicate index must be collapsed, got %v ok=%v", items, ok)
	}
	for _, item := range items {
		if item.Level > 2 || item.Index < 0 {
			t.Fatalf("invalid item survived: %v", item)
		}
	}
}

package app

import (
	"reflect"
	"strings"
	"testing"

	"github.com/oligot/go-mod-upgrade/internal/cooldown"
	"github.com/oligot/go-mod-upgrade/internal/module"
)

func mods(names ...string) []module.Module {
	var out []module.Module
	for _, n := range names {
		out = append(out, module.Module{Name: n})
	}
	return out
}

func names(r dirResult) []string {
	var out []string
	for _, m := range r.modules {
		out = append(out, m.Name)
	}
	return out
}

func TestSelectModulesNoNamesKeepsAll(t *testing.T) {
	results := []dirResult{{dir: "d", modules: mods("a", "b")}}
	got, err := selectModules(results, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, results) {
		t.Errorf("got %+v, want %+v", got, results)
	}
}

func TestSelectModulesFilters(t *testing.T) {
	results := []dirResult{{dir: "d", modules: mods("a", "b", "c")}}
	got, err := selectModules(results, []string{"c", "a"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "c"}; !reflect.DeepEqual(names(got[0]), want) {
		t.Errorf("got %v, want %v", names(got[0]), want)
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(names(results[0]), want) {
		t.Errorf("input mutated: %v", names(results[0]))
	}
}

func TestSelectModulesAcrossDirs(t *testing.T) {
	results := []dirResult{
		{dir: "d1", modules: mods("x")},
		{dir: "d2", modules: mods("x")},
		{dir: "d3", modules: mods("y")},
	}
	got, err := selectModules(results, []string{"x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d results, want 3", len(got))
	}
	for i, want := range [][]string{{"x"}, {"x"}, nil} {
		if !reflect.DeepEqual(names(got[i]), want) {
			t.Errorf("dir %d: got %v, want %v", i, names(got[i]), want)
		}
	}
}

func TestSelectModulesUnmatched(t *testing.T) {
	results := []dirResult{{dir: "d", modules: mods("a")}}
	_, err := selectModules(results, []string{"a", "nope"})
	if err == nil || !strings.Contains(err.Error(), `no upgrade available for "nope"`) {
		t.Errorf("got %v", err)
	}
}

func TestSelectModulesHeldByCooldown(t *testing.T) {
	results := []dirResult{{dir: "d", held: []cooldown.Held{{Name: "h"}}}}
	_, err := selectModules(results, []string{"h"})
	if err == nil || !strings.Contains(err.Error(), `"h" is held back by cooldown`) {
		t.Errorf("got %v", err)
	}
}

func TestSelectModulesOldMajorPathHints(t *testing.T) {
	results := []dirResult{{dir: "d", modules: []module.Module{
		{Name: "github.com/x/y/v2", OldName: "github.com/x/y", IsMajorUpgrade: true},
	}}}
	_, err := selectModules(results, []string{"github.com/x/y"})
	if err == nil || !strings.Contains(err.Error(), `use the new path "github.com/x/y/v2"`) {
		t.Errorf("got %v", err)
	}
}

func TestSelectModulesReportsAllUnmatched(t *testing.T) {
	results := []dirResult{{dir: "d", modules: mods("a")}}
	_, err := selectModules(results, []string{"z", "a", "y"})
	if err == nil {
		t.Fatal("want error")
	}
	want := "no upgrade available for \"z\"\nno upgrade available for \"y\""
	if err.Error() != want {
		t.Errorf("got %q, want %q", err.Error(), want)
	}
}

func TestSelectModulesFiltersHeld(t *testing.T) {
	results := []dirResult{{dir: "d", modules: mods("a"), held: []cooldown.Held{{Name: "h"}}}}
	got, err := selectModules(results, []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got[0].held) != 0 {
		t.Errorf("held not filtered: %+v", got[0].held)
	}
	if len(results[0].held) != 1 {
		t.Errorf("input mutated: %+v", results[0].held)
	}
}

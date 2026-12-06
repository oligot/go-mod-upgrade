package app

import (
	"errors"
	"fmt"
	"slices"

	"github.com/oligot/go-mod-upgrade/internal/cooldown"
	"github.com/oligot/go-mod-upgrade/internal/module"
)

// selectModules keeps, in every directory, only the modules (and held-back
// modules) named exactly in names. A name matching no module in any directory is an error, so a typo
// can't silently upgrade nothing; all such names are reported together, in
// argument order. No names keeps everything.
func selectModules(results []dirResult, names []string) ([]dirResult, error) {
	if len(names) == 0 {
		return results, nil
	}
	matched := map[string]bool{}
	selected := make([]dirResult, len(results))
	for i, r := range results {
		var kept []module.Module
		for _, m := range r.modules {
			if slices.Contains(names, m.Name) {
				kept = append(kept, m)
				matched[m.Name] = true
			}
		}
		r.modules = kept
		var held []cooldown.Held
		for _, h := range r.held {
			if slices.Contains(names, h.Name) {
				held = append(held, h)
			}
		}
		r.held = held
		selected[i] = r
	}

	var errs []error
	for _, name := range names {
		if !matched[name] {
			errs = append(errs, unmatched(results, name))
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return selected, nil
}

// unmatched explains why name selected nothing: an old major path, a module
// held back by cooldown, or simply no upgrade.
func unmatched(results []dirResult, name string) error {
	for _, r := range results {
		for _, m := range r.modules {
			if m.OldName == name {
				return fmt.Errorf("no upgrade available for %q: use the new path %q", name, m.Name)
			}
		}
	}
	for _, r := range results {
		if slices.ContainsFunc(r.held, func(h cooldown.Held) bool { return h.Name == name }) {
			return fmt.Errorf("%q is held back by cooldown", name)
		}
	}
	return fmt.Errorf("no upgrade available for %q", name)
}

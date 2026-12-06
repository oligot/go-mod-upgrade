package app

import (
	"encoding/json"
	"io"
	"time"

	"github.com/oligot/go-mod-upgrade/internal/module"
)

// report is the machine-readable form of --list; slices are never nil so they
// encode as [] rather than null.
type report struct {
	Modules  []reportModule `json:"modules"`
	Held     []reportHeld   `json:"held"`
	Warnings []string       `json:"warnings"`
}

type reportModule struct {
	Dir        string          `json:"dir"`
	Name       string          `json:"name"`
	OldName    string          `json:"oldName,omitempty"`
	From       string          `json:"from"`
	To         string          `json:"to"`
	Type       string          `json:"type"`
	Prerelease bool            `json:"prerelease"`
	Unstable   bool            `json:"unstable"`
	Published  time.Time       `json:"published,omitzero"`
	Cooldown   *reportCooldown `json:"cooldown,omitempty"`
}

type reportCooldown struct {
	Version string `json:"version"`
	Age     string `json:"age"`
}

type reportHeld struct {
	Dir     string `json:"dir"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Age     string `json:"age"`
}

func writeReport(w io.Writer, results []dirResult) error {
	rep := report{Modules: []reportModule{}, Held: []reportHeld{}, Warnings: []string{}}
	for _, r := range results {
		for _, m := range r.modules {
			rm := reportModule{
				Dir:        r.dir,
				Name:       m.Name,
				OldName:    m.OldName,
				From:       m.From.String(),
				To:         m.To.String(),
				Type:       m.Type(),
				Prerelease: m.Prerelease(),
				Unstable:   m.Unstable(),
				Published:  m.ToTime,
			}
			if m.Cooldown != nil {
				rm.Cooldown = &reportCooldown{m.Cooldown.Version.String(), module.FormatAge(m.Cooldown.Age)}
			}
			rep.Modules = append(rep.Modules, rm)
		}
		for _, h := range r.held {
			rep.Held = append(rep.Held, reportHeld{r.dir, h.Name, h.Version.String(), module.FormatAge(h.Age)})
		}
		rep.Warnings = append(rep.Warnings, r.warnings...)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

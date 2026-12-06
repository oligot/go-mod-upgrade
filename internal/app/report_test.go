package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/oligot/go-mod-upgrade/internal/cooldown"
	"github.com/oligot/go-mod-upgrade/internal/module"
)

func TestWriteReport(t *testing.T) {
	v := semver.MustParse
	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	results := []dirResult{
		{dir: "a", modules: []module.Module{{
			Name: "ex.com/m/v2", OldName: "ex.com/m", From: v("1.0.0"), To: v("2.0.0"),
			IsMajorUpgrade: true, ToTime: ts,
			Cooldown: &module.Cooldown{Version: v("1.9.0"), Age: 36 * time.Hour},
		}}, held: []cooldown.Held{{Name: "h", Version: v("0.2.0"), Age: time.Hour}}, warnings: []string{"w1"}},
		{dir: "b", modules: []module.Module{{Name: "ex.com/z", From: v("0.1.0"), To: v("0.2.0")}}},
	}
	var buf bytes.Buffer
	if err := writeReport(&buf, results); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Modules  []map[string]any `json:"modules"`
		Held     []map[string]any `json:"held"`
		Warnings []string         `json:"warnings"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Modules) != 2 || len(got.Held) != 1 || len(got.Warnings) != 1 || got.Warnings[0] != "w1" {
		t.Fatalf("unexpected shape: %s", buf.String())
	}
	a, b := got.Modules[0], got.Modules[1]
	for k, want := range map[string]any{
		"dir": "a", "name": "ex.com/m/v2", "oldName": "ex.com/m", "from": "1.0.0", "to": "2.0.0",
		"type": "major", "prerelease": false, "unstable": false, "published": "2026-01-02T03:04:05Z",
	} {
		if a[k] != want {
			t.Errorf("a[%s] = %v, want %v", k, a[k], want)
		}
	}
	cd, _ := a["cooldown"].(map[string]any)
	if cd["version"] != "1.9.0" || cd["age"] != module.FormatAge(36*time.Hour) {
		t.Errorf("cooldown = %v", a["cooldown"])
	}
	if b["dir"] != "b" || b["unstable"] != true {
		t.Errorf("b = %v", b)
	}
	for _, k := range []string{"oldName", "cooldown", "published"} {
		if _, ok := b[k]; ok {
			t.Errorf("b should omit %s", k)
		}
	}
	h := got.Held[0]
	if h["dir"] != "a" || h["name"] != "h" || h["version"] != "0.2.0" || h["age"] != module.FormatAge(time.Hour) {
		t.Errorf("held = %v", h)
	}
}

func TestWriteReportEmpty(t *testing.T) {
	var buf bytes.Buffer
	if err := writeReport(&buf, []dirResult{{dir: "a"}}); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(buf.Bytes()) {
		t.Fatal("invalid JSON")
	}
	for _, s := range []string{`"modules": []`, `"held": []`, `"warnings": []`} {
		if !strings.Contains(buf.String(), s) {
			t.Errorf("missing %s in %s", s, buf.String())
		}
	}
}

func TestRunJSONRequiresList(t *testing.T) {
	err := (&AppEnv{JSON: true}).Run()
	if err == nil || !strings.Contains(err.Error(), "--json requires --list") {
		t.Fatalf("err = %v", err)
	}
}

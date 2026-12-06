package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/apex/log"
	"github.com/briandowns/spinner"
	"github.com/fatih/color"
	"golang.org/x/mod/modfile"

	"github.com/oligot/go-mod-upgrade/internal/cooldown"
	"github.com/oligot/go-mod-upgrade/internal/discover"
	"github.com/oligot/go-mod-upgrade/internal/module"
	"github.com/oligot/go-mod-upgrade/internal/prompt"
)

type AppEnv struct {
	Verbose  bool
	Force    bool
	List     bool
	JSON     bool
	PageSize int
	Hook     string
	Ignore   []string
	NoMajor  bool
	NoCache  bool
	Cooldown string
	// Only restricts the upgrade to these module paths; empty means all.
	Only []string

	// window is the parsed Cooldown, set by Run.
	window time.Duration
}

func (app *AppEnv) Run() error {
	if app.JSON && !app.List {
		return errors.New("--json requires --list")
	}
	if app.Verbose {
		log.SetLevel(log.DebugLevel)
	}
	ignore, err := discover.CompileIgnore(app.Ignore)
	if err != nil {
		return err
	}
	if app.Cooldown != "" {
		app.window, err = cooldown.ParseDuration(app.Cooldown)
		if err != nil {
			return err
		}
		log.WithField("cooldown", app.window).Debug("Cooldown window")
	}
	// Deliberately not routed through discover.Exec: that sets GOWORK=off,
	// which would make this always report "off" and break workspace detection.
	gw, err := exec.Command("go", "env", "GOWORK").Output()
	if err != nil {
		return err
	}
	gowork := strings.TrimSpace(string(gw))
	paths, err := workspacePaths(gowork)
	if err != nil {
		return err
	}

	// Every directory is discovered before any is acted on, so that module
	// arguments are checked against the whole walk before anything changes.
	var results []dirResult
	for _, path := range paths {
		dir := path
		if !filepath.IsAbs(path) {
			dir = filepath.Join(filepath.Dir(gowork), path)
		}
		log.WithField("dir", dir).Debug("Discovering directory")
		r, err := app.discoverDir(dir, ignore, app.window)
		if err != nil {
			return err
		}
		results = append(results, r)
	}
	results, err = selectModules(results, app.Only)
	if err != nil {
		return err
	}
	if app.JSON {
		return writeReport(os.Stdout, results)
	}
	for _, r := range results {
		// A directory with none of the named modules has nothing to say:
		// "All modules are up to date" there would be misleading.
		if len(app.Only) > 0 && len(r.modules) == 0 && len(r.held) == 0 {
			continue
		}
		if err := app.actDir(r); err != nil {
			// Ctrl+C means stop the whole walk, not just this module: handle
			// the abort here rather than inside actDir.
			if errors.Is(err, prompt.ErrAborted) {
				log.Info("Bye")
				return nil
			}
			return err
		}
	}
	return nil
}

// workspacePaths returns the module directories to walk: the current directory
// outside workspace mode, every `use` entry of the go.work file inside it.
func workspacePaths(gowork string) ([]string, error) {
	if gowork == "" || gowork == "off" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		return []string{cwd}, nil
	}
	log.WithField("gowork", gowork).Info("Workspace mode")
	content, err := os.ReadFile(gowork)
	if err != nil {
		return nil, err
	}
	work, err := modfile.ParseWork("go.work", content, nil)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, use := range work.Use {
		if use != nil {
			paths = append(paths, use.Path)
		}
	}
	return paths, nil
}

// dirResult is what discovery found in one module directory.
type dirResult struct {
	dir      string
	modules  []module.Module
	held     []cooldown.Held
	warnings []string
}

// discoverDir finds the upgradable modules of one module directory, applying
// the cooldown window. It prints nothing to stdout.
func (app *AppEnv) discoverDir(dir string, ignore []*regexp.Regexp, window time.Duration) (dirResult, error) {
	d := discover.Discoverer{Run: discover.Exec, Dir: dir, Ignore: ignore}
	found, err := withSpinner(" Discovering modules...", func() (discovered, error) {
		modules, err := d.Modules()
		if err != nil {
			return discovered{}, err
		}
		if app.NoMajor {
			return discovered{modules: modules}, nil
		}
		major, logs, warnings := d.MajorUpgrades(app.NoCache)
		return discovered{modules: append(modules, major...), logs: logs, warnings: warnings}, nil
	})
	if err != nil {
		return dirResult{}, err
	}
	// Held until the spinner has stopped: a log line drawn over it corrupts
	// the line.
	for _, logFn := range found.logs {
		logFn()
	}
	for _, w := range found.warnings {
		log.Warn(w)
	}
	modules := found.modules
	// Asked per directory: workspace members can pin different toolchains.
	supported, err := d.ToolsSupported()
	if err != nil {
		return dirResult{}, err
	}
	log.WithFields(log.Fields{
		"dir":       dir,
		"supported": supported,
	}).Debug("Tool support")
	if supported {
		toolModules, err := withSpinner(" Discovering tool modules...", d.Tools)
		if err != nil {
			return dirResult{}, err
		}
		modules = append(modules, toolModules...)
	}

	var held []cooldown.Held
	if window > 0 {
		modules, held = cooldown.Filter(modules, window, time.Now(), d.Versions)
	}
	return dirResult{dir: dir, modules: modules, held: held, warnings: found.warnings}, nil
}

// actDir reports what discovery found in one directory, then lists, updates or
// prompts for its modules.
func (app *AppEnv) actDir(r dirResult) error {
	log.WithField("dir", r.dir).Info("Using directory")
	printHeld(r.held, app.window)
	if len(r.modules) == 0 {
		// Everything held back by cooldown is not the same as everything being
		// up to date, and printHeld has already said so.
		if len(r.held) == 0 {
			fmt.Println("All modules are up to date")
		}
		return nil
	}
	if app.List {
		listModules(r.modules)
		return nil
	}
	if app.Force {
		log.Debug("Update all modules in non-interactive mode...")
		return update(r.dir, r.modules, app.Hook)
	}
	selected, err := prompt.Choose(r.modules, app.PageSize)
	if err != nil {
		return err
	}
	return update(r.dir, selected, app.Hook)
}

// discovered is what one discovery pass produces: the modules, plus the log
// lines that pass deferred until the spinner was gone.
type discovered struct {
	modules  []module.Module
	logs     []func()
	warnings []string
}

// withSpinner runs fn behind the discovery spinner and clears the line
// afterwards, the way the discovery functions used to do inline.
func withSpinner[T any](suffix string, fn func() (T, error)) (T, error) {
	var zero T
	s := spinner.New(spinner.CharSets[14], 100*time.Millisecond)
	if err := s.Color("yellow"); err != nil {
		return zero, err
	}
	s.Suffix = suffix
	// stderr keeps stdout for results only.
	s.Writer = os.Stderr
	s.Start()

	result, err := fn()

	s.Stop()
	// Clear line
	fmt.Fprintf(os.Stderr, "\r%s\r", strings.Repeat(" ", len(s.Suffix)+1))
	return result, err
}

// printHeld reports the modules whose updates the cooldown window withheld, so
// that they don't disappear from the output silently.
func printHeld(held []cooldown.Held, window time.Duration) {
	if len(held) == 0 {
		return
	}
	plural := "s"
	if len(held) == 1 {
		plural = ""
	}
	c := color.New(color.FgYellow).SprintFunc()
	header := fmt.Sprintf("%d module%s held back by cooldown (%s):", len(held), plural, module.FormatAge(window))
	if _, err := fmt.Fprintf(color.Output, "%s\n", c(header)); err != nil {
		log.WithError(err).Error("Error while printing held back modules")
		return
	}
	for _, h := range held {
		if _, err := fmt.Fprintf(color.Output, "  %s %s (%s old)\n", h.Name, h.Version, module.FormatAge(h.Age)); err != nil {
			log.WithFields(log.Fields{
				"error": err,
				"name":  h.Name,
			}).Error("Error while printing held back module")
		}
	}
}

func listModules(modules []module.Module) {
	maxName, maxFrom := module.MaxWidths(modules)
	for _, x := range modules {
		from := x.FormatFrom(maxFrom)
		_, err := fmt.Fprintf(color.Output, "%s %s -> %s%s\n", x.FormatName(maxName), from, x.FormatTo(), x.FormatCooldown())
		if err != nil {
			log.WithFields(log.Fields{
				"error": err,
				"name":  x.Name,
			}).Error("Error while listing module")
		}
	}
}

// runGo runs a go command in dir. Deliberately not routed through
// discover.Exec: the update commands run without GOWORK=off today, and setting
// it would be a silent behaviour change.
func runGo(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

func update(dir string, modules []module.Module, hook string) error {
	for _, x := range modules {
		_, err := fmt.Fprintf(color.Output, "Updating %s to version %s...\n", x.FormatName(len(x.Name)), x.FormatTo())
		if err != nil {
			log.WithFields(log.Fields{
				"error": err,
				"name":  x.Name,
			}).Error("Error while updating module")
		}
		// The version is pinned rather than left to `go get <module>`: the bare
		// form means @upgrade, which resolves to that path's latest — a
		// different module path after a major upgrade, and the very version
		// cooldown withheld otherwise.
		target := x.Name + "@" + x.To.Original()
		if out, err := runGo(dir, "get", target); err != nil {
			return fmt.Errorf("go get %s: %w: %s", target, err, strings.TrimSpace(string(out)))
		}

		if x.IsMajorUpgrade {
			// go.mod already requires the new major at this point, so a
			// failure below never leaves imports pointing at a missing module.
			if err := module.RewriteImportsInProject(dir, x.OldName, x.Name); err != nil {
				return fmt.Errorf("rewriting imports from %s to %s: %w", x.OldName, x.Name, err)
			}
			if out, err := runGo(dir, "get", x.OldName+"@none"); err != nil {
				return fmt.Errorf("go get %s@none: %w: %s", x.OldName, err, strings.TrimSpace(string(out)))
			}
			if out, err := runGo(dir, "mod", "tidy"); err != nil {
				return fmt.Errorf("go mod tidy: %w: %s", err, strings.TrimSpace(string(out)))
			}
			fmt.Printf("✅ Automatically upgraded imports and dependencies from '%s' to '%s'.\n", x.OldName, x.Name)
		}
		if hook != "" {
			// cmd.Dir reproduces both halves of the old os.Chdir behaviour: the
			// child's cwd is the module directory, and a relative hook path
			// resolves against that directory.
			cmd := exec.Command(
				hook,
				x.Name,
				x.From.String(),
				x.To.String(),
			)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				return fmt.Errorf("hook %s: %w: %s", hook, err, strings.TrimSpace(string(out)))
			}
			log.Info(string(out))
		}
	}
	return nil
}

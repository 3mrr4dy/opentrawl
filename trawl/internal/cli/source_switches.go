package cli

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	"github.com/opentrawl/opentrawl/trawlkit"
	"github.com/opentrawl/opentrawl/trawlkit/config"
	"github.com/opentrawl/opentrawl/trawlkit/render"
)

// Source switches let the person turn any registered source off or on.
// A disabled source is left out of the installed trawler set, so every
// command, update, search, the MCP server and AppWire skip it the same way.
// Its archive stays on disk untouched; turning it on again restores it.
//
// The switches live in their own file so an upstream build that does not know
// them still reads its own config.toml unchanged.
const sourceSwitchesFileName = "sources.toml"

type sourceSwitches struct {
	DisabledSources []string `toml:"disabled_sources"`
}

func sourceSwitchesPath(stateRoot string) string {
	return filepath.Join(stateRoot, "trawl", sourceSwitchesFileName)
}

func resolveSourceSwitchStateRoot(stateRoot string) string {
	if strings.TrimSpace(stateRoot) != "" {
		return stateRoot
	}
	resolved, err := trawlkit.ResolveStateRoot("")
	if err != nil {
		return ""
	}
	return resolved
}

func loadSourceSwitches(stateRoot string) (sourceSwitches, error) {
	var switches sourceSwitches
	stateRoot = resolveSourceSwitchStateRoot(stateRoot)
	if stateRoot == "" {
		return switches, nil
	}
	err := config.LoadTOMLFileIfPresent(sourceSwitchesPath(stateRoot), &switches)
	return switches, err
}

// disabledSourceIdentities reads the switches for discovery. An unreadable
// file disables nothing: discovery must never hide sources by accident.
func disabledSourceIdentities(stateRoot string) map[string]struct{} {
	switches, err := loadSourceSwitches(stateRoot)
	if err != nil {
		return nil
	}
	disabled := make(map[string]struct{}, len(switches.DisabledSources))
	for _, identity := range switches.DisabledSources {
		if identity = strings.ToLower(strings.TrimSpace(identity)); identity != "" {
			disabled[identity] = struct{}{}
		}
	}
	return disabled
}

func saveSourceSwitches(stateRoot string, disabled map[string]struct{}) error {
	identities := make([]string, 0, len(disabled))
	for identity := range disabled {
		identities = append(identities, identity)
	}
	sort.Strings(identities)
	return config.WriteTOML(sourceSwitchesPath(stateRoot), sourceSwitches{DisabledSources: identities}, 0o600)
}

// allSwitchableTrawlers is every registered source, ignoring the switches.
func allSwitchableTrawlers(ctx context.Context, stateRoot string) []InstalledTrawler {
	return buildRegisteredTrawlerManifestSnapshotWithSwitches(ctx, stateRoot, false, nil).installedTrawlers
}

type SourcesCmd struct {
	List SourcesListCmd `cmd:"" default:"withargs" help:"List every source and whether it is on"`
	Off  SourcesOffCmd  `cmd:"" aliases:"disable" help:"Turn sources off: trawl, updates and agents skip them; archives are kept"`
	On   SourcesOnCmd   `cmd:"" aliases:"enable" help:"Turn sources back on"`
}

type SourcesListCmd struct{}

type SourcesOffCmd struct {
	Sources []string `arg:"" name:"source" help:"Sources to turn off, such as telegram twitter"`
}

type SourcesOnCmd struct {
	Sources []string `arg:"" name:"source" help:"Sources to turn on, such as telegram, or all"`
}

func (c *SourcesListCmd) Run(r *Runtime) error {
	disabled := disabledSourceIdentities(r.stateRoot)
	trawlers := allSwitchableTrawlers(r.ctx, r.stateRoot)
	rows := make([]render.SourceSwitchRowPresentation, 0, len(trawlers))
	for _, trawler := range trawlers {
		identity := installedTrawlerIdentityText(trawler)
		_, off := disabled[identity]
		rows = append(rows, render.SourceSwitchRowPresentation{
			SourceCommandName: firstNonEmpty(trawlerCommandToken(trawler), identity),
			SourceDisplayName: trawlerHumanName(trawler),
			SourceIsEnabled:   !off,
		})
	}
	return r.output.WriteSourceSwitchList(rows)
}

func (c *SourcesOffCmd) Run(r *Runtime) error {
	return r.switchSources(c.Sources, false)
}

func (c *SourcesOnCmd) Run(r *Runtime) error {
	return r.switchSources(c.Sources, true)
}

func (r *Runtime) switchSources(names []string, enable bool) error {
	if len(names) == 0 {
		return render.SourceSwitchCommandIsWrong("Name a source, such as trawl sources off telegram")
	}
	switches, err := loadSourceSwitches(r.stateRoot)
	if err != nil {
		return render.SourceSwitchOperationFailed("Cannot read " + sourceSwitchesPath(r.stateRoot) + ": " + err.Error())
	}
	disabled := make(map[string]struct{}, len(switches.DisabledSources))
	for _, identity := range switches.DisabledSources {
		if identity = strings.ToLower(strings.TrimSpace(identity)); identity != "" {
			disabled[identity] = struct{}{}
		}
	}
	trawlers := allSwitchableTrawlers(r.ctx, r.stateRoot)
	var selected []InstalledTrawler
	if enable && len(names) == 1 && strings.EqualFold(strings.TrimSpace(names[0]), "all") {
		selected = trawlers
	} else {
		selected, err = r.selectInstalledTrawlers(trawlers, names)
		if err != nil {
			return err
		}
	}
	displayNames := make([]string, 0, len(selected))
	for _, trawler := range selected {
		identity := installedTrawlerIdentityText(trawler)
		if enable {
			delete(disabled, identity)
		} else {
			disabled[identity] = struct{}{}
		}
		displayNames = append(displayNames, trawlerHumanName(trawler))
	}
	if err := saveSourceSwitches(r.stateRoot, disabled); err != nil {
		return render.SourceSwitchOperationFailed("Cannot save " + sourceSwitchesPath(r.stateRoot) + ": " + err.Error())
	}
	return r.output.WriteSourceSwitchChanged(displayNames, enable)
}

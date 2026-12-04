package cli

import (
	"context"
	"testing"
)

func TestSourceSwitchesHideDisabledSourcesEverywhere(t *testing.T) {
	stateRoot := t.TempDir()
	t.Setenv("OPENTRAWL_STATE_ROOT", stateRoot)

	if err := saveSourceSwitches(stateRoot, map[string]struct{}{"telegram": {}, "gmail": {}}); err != nil {
		t.Fatal(err)
	}

	for _, trawler := range discoverInstalledTrawlers(context.Background()) {
		switch installedTrawlerIdentityText(trawler) {
		case "telegram", "gmail":
			t.Fatalf("%s is switched off but still installed", installedTrawlerIdentityText(trawler))
		}
	}

	snapshot := buildRegisteredTrawlerManifestSnapshotForContext(context.Background(), stateRoot, true)
	seen := map[string]bool{}
	for _, entry := range snapshot.registeredTrawlerCatalogEntries {
		identity := entry.GetRegisteredTrawlerManifest().GetRegisteredTrawler().GetRegisteredTrawlerIdentity()
		seen[identity] = entry.GetRegisteredTrawlerIsEnabled()
	}
	for _, identity := range []string{"telegram", "gmail"} {
		enabled, present := seen[identity]
		if !present || enabled {
			t.Fatalf("catalogue entry %s: present=%v enabled=%v, want present and not enabled", identity, present, enabled)
		}
	}
	if !seen["whatsapp"] {
		t.Fatal("whatsapp should stay enabled")
	}

	if len(allSwitchableTrawlers(context.Background(), stateRoot)) <= len(discoverInstalledTrawlers(context.Background())) {
		t.Fatal("switchable sources must include the disabled ones")
	}
}

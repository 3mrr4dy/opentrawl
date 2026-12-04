package cli

import (
	"os"
	"path/filepath"
	"strings"
)

const localSkillOverrideFileName = "SKILL.md"

// SkillCmd prints the local override at <stateRoot>/trawl/SKILL.md when
// present, or the embedded canonical OpenTrawl SKILL.md document otherwise.
type SkillCmd struct{}

func (c *SkillCmd) Run(r *Runtime) error {
	if r != nil && strings.TrimSpace(r.stateRoot) != "" {
		overridePath := filepath.Join(r.stateRoot, "trawl", localSkillOverrideFileName)
		if data, err := os.ReadFile(overridePath); err == nil && strings.TrimSpace(string(data)) != "" {
			return r.output.WriteBundledAgentSkillMarkdown(string(data))
		}
	}
	return r.output.WriteBundledAgentSkillMarkdown(canonicalOpenTrawlSkillMarkdown)
}

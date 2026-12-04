package render

import "strings"

// Output for trawl sources: turning registered sources on and off.

// SourceSwitchRowPresentation is one source in trawl sources.
type SourceSwitchRowPresentation struct {
	SourceCommandName string
	SourceDisplayName string
	SourceIsEnabled   bool
}

// SourceSwitchCommandIsWrong words a bad trawl sources command line.
func SourceSwitchCommandIsWrong(reason string) CommandFailure {
	return commandIsWrong(ensureTrailingPeriod(strings.TrimSpace(reason)))
}

// SourceSwitchOperationFailed words a trawl sources failure.
func SourceSwitchOperationFailed(reason string) CommandFailure {
	return archiveOrOperationFailed(ensureTrailingPeriod(strings.TrimSpace(reason)))
}

// WriteSourceSwitchList renders every registered source and whether it is on.
func (output TrawlCommandOutput) WriteSourceSwitchList(sources []SourceSwitchRowPresentation) error {
	writer := output.standardOutput
	if len(sources) == 0 {
		return writeLine(writer, "No sources are registered.")
	}
	rows := make([][]string, 0, len(sources))
	for _, source := range sources {
		state := "on"
		if !source.SourceIsEnabled {
			state = "off"
		}
		rows = append(rows, []string{source.SourceCommandName, state, source.SourceDisplayName})
	}
	if err := writeTable(writer, []TableColumn{
		{Header: "source", MinimumWidth: 8, NeverTruncateCellValues: true},
		{Header: "state", MinimumWidth: 5, NeverTruncateCellValues: true},
		{Header: "name", Wrap: true},
	}, rows, 2); err != nil {
		return err
	}
	return writeNextCommands(writer, []NextCommand{
		nextCommandWithLabel(nextCommandLabelHelp, "sources", "off", "SOURCE"),
		nextCommandWithLabel(nextCommandLabelHelp, "sources", "on", "SOURCE"),
	})
}

// WriteSourceSwitchChanged confirms sources turned on or off.
func (output TrawlCommandOutput) WriteSourceSwitchChanged(sourceDisplayNames []string, enabled bool) error {
	sentence := strings.Join(sourceDisplayNames, ", ")
	pronoun, archives := "it", "its archive is"
	if len(sourceDisplayNames) > 1 {
		pronoun, archives = "them", "their archives are"
	}
	if enabled {
		sentence += " turned on. trawl, the MCP server and updates use " + pronoun + " again."
	} else {
		sentence += " turned off. trawl, the MCP server and updates skip " + pronoun + "; " + archives + " kept."
	}
	return writeLines(output.standardOutput, Wrap(sentence, OutputWidth(output.standardOutput)))
}

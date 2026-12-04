package cli

import (
	"context"
	"path/filepath"
	"strings"

	command "github.com/opentrawl/opentrawl/trawlkit/proto/trawl/command"
	ckstore "github.com/opentrawl/opentrawl/trawlkit/store"
)

const whatsappMessageRefPrefix = "whatsapp:msg/"

// extractFullOutputFlag strips --full / -full from trawler command arguments
// so both `trawl messages --full` and `trawl whatsapp messages --full` work
// across built-in trawlers and bundled plugins without changing plugin IPC.
func extractFullOutputFlag(arguments []string) ([]string, bool) {
	filtered := make([]string, 0, len(arguments))
	full := false
	for index, argument := range arguments {
		if argument == "--" {
			filtered = append(filtered, arguments[index:]...)
			break
		}
		if argument == "--full" || argument == "-full" || argument == "--full=true" {
			full = true
			continue
		}
		if argument == "--full=false" {
			full = false
			continue
		}
		filtered = append(filtered, argument)
	}
	return filtered, full
}

// lookupWhatsAppMediaPathsForMessageList resolves local media_path values for
// WhatsApp messages in a MessageListResponse using the read-only archive DB.
func lookupWhatsAppMediaPathsForMessageList(
	ctx context.Context,
	stateRoot string,
	response *command.TrawlerCommandResponse,
) map[string]string {
	if response == nil || strings.TrimSpace(stateRoot) == "" {
		return nil
	}
	list := response.GetMessageListResponse()
	if list == nil {
		return nil
	}
	records := list.GetMessageRecordsNewestFirst()
	if len(records) == 0 {
		return nil
	}
	msgIDs := make([]any, 0, len(records))
	placeholders := make([]string, 0, len(records))
	seen := make(map[string]struct{}, len(records))
	for _, record := range records {
		if record == nil {
			continue
		}
		ref := strings.TrimSpace(record.GetCanonicalRecordReference().GetCanonicalArchiveRecordReference())
		if !strings.HasPrefix(ref, whatsappMessageRefPrefix) {
			continue
		}
		msgID := strings.TrimPrefix(ref, whatsappMessageRefPrefix)
		if msgID == "" {
			continue
		}
		if _, dup := seen[msgID]; dup {
			continue
		}
		seen[msgID] = struct{}{}
		msgIDs = append(msgIDs, msgID)
		placeholders = append(placeholders, "?")
	}
	if len(msgIDs) == 0 {
		return nil
	}
	dbPath := filepath.Join(stateRoot, "whatsapp", "whatsapp.db")
	st, err := ckstore.OpenReadOnly(ctx, dbPath)
	if err != nil {
		return nil
	}
	defer func() { _ = st.Close() }()

	query := `select msg_id, coalesce(media_path, '') from messages where msg_id in (` + strings.Join(placeholders, ",") + `) and coalesce(media_path, '') <> ''`
	rows, err := st.DB().QueryContext(ctx, query, msgIDs...)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]string)
	for rows.Next() {
		var msgID, mediaPath string
		if err := rows.Scan(&msgID, &mediaPath); err != nil {
			continue
		}
		if mediaPath = strings.TrimSpace(mediaPath); mediaPath != "" {
			out[whatsappMessageRefPrefix+msgID] = mediaPath
		}
	}
	return out
}

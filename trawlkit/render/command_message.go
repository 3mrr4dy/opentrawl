package render

import (
	"io"
	"strings"

	message "github.com/opentrawl/opentrawl/trawlkit/proto/trawl/message"
)

func writeTrawlerMessageListResponse(
	writer io.Writer,
	response *message.MessageListResponse,
	globallyRoutableTrawlLinksByCanonicalRecordReference GloballyRoutableTrawlLinksByCanonicalArchiveRecordReference,
) error {
	if response == nil {
		return nil
	}
	conversationDisplayNameForMessagesInOneConversation := strings.TrimSpace(
		response.GetConversationDisplayNameForMessageRecordsRestrictedToOneConversation(),
	)
	if conversationDisplayNameForMessagesInOneConversation != "" {
		if err := writeLines(writer, Wrap(
			"Messages in "+conversationDisplayNameForMessagesInOneConversation,
			OutputWidth(writer),
		)); err != nil {
			return err
		}
		if err := writeLine(writer, ""); err != nil {
			return err
		}
	}
	messageRecords := response.GetMessageRecordsNewestFirst()
	if len(messageRecords) == 0 {
		return writeLine(writer, "No messages match.")
	}
	rows := make([]messageListDisplayRow, 0, len(messageRecords))
	for _, messageRecord := range messageRecords {
		if messageRecord == nil {
			continue
		}
		row := messageListDisplayRow{
			when: formatArchiveRecordAssociatedTime(messageRecord.GetMessageTime(), localTimeWithUTCOffsetForListRow),
			displayedMessageOrMedia: messageTextAndMediaForHumanOutput(
				messageRecord.GetMessageText(),
				messageRecord.GetMessageMedia(),
			),
			globallyRoutableTrawlLink: globallyRoutableTrawlLinkText(
				globallyRoutableTrawlLinksByCanonicalRecordReference.
					globallyRoutableTrawlLinkForCanonicalArchiveRecordReference(
						messageRecord.GetCanonicalRecordReference(),
					),
			),
		}
		row.who = formatSendersAndRecipients(messageRecord.GetPeopleRelatedToMessage())
		if conversationDisplayNameForMessagesInOneConversation == "" {
			row.where = strings.Join(containerNamesThatAreNotPeople(
				[]string{messageRecord.GetConversationDisplayName()},
				messageRecord.GetPeopleRelatedToMessage(),
			), "")
		}
		rows = append(rows, row)
	}
	return writeMessageListRows(writer, rows)
}

func writeTrawlerFullMessageListResponse(
	writer io.Writer,
	response *message.MessageListResponse,
	globallyRoutableTrawlLinksByCanonicalRecordReference GloballyRoutableTrawlLinksByCanonicalArchiveRecordReference,
	mediaPathsByCanonicalRecordReference map[string]string,
) error {
	if response == nil {
		return nil
	}
	conversationDisplayName := strings.TrimSpace(
		response.GetConversationDisplayNameForMessageRecordsRestrictedToOneConversation(),
	)
	if conversationDisplayName != "" {
		if err := writeLine(writer, "Messages in "+conversationDisplayName); err != nil {
			return err
		}
		if err := writeLine(writer, ""); err != nil {
			return err
		}
	}
	messageRecords := response.GetMessageRecordsNewestFirst()
	if len(messageRecords) == 0 {
		return writeLine(writer, "No messages match.")
	}
	for index, messageRecord := range messageRecords {
		if messageRecord == nil {
			continue
		}
		when := formatArchiveRecordAssociatedTime(messageRecord.GetMessageTime(), localTimeWithUTCOffsetForListRow)
		who := formatSendersAndRecipients(messageRecord.GetPeopleRelatedToMessage())
		link := globallyRoutableTrawlLinkText(
			globallyRoutableTrawlLinksByCanonicalRecordReference.
				globallyRoutableTrawlLinkForCanonicalArchiveRecordReference(
					messageRecord.GetCanonicalRecordReference(),
				),
		)
		headerParts := make([]string, 0, 4)
		if when != "" {
			headerParts = append(headerParts, when)
		}
		if who != "" {
			headerParts = append(headerParts, who)
		}
		if conversationDisplayName == "" {
			if where := strings.Join(containerNamesThatAreNotPeople(
				[]string{messageRecord.GetConversationDisplayName()},
				messageRecord.GetPeopleRelatedToMessage(),
			), ""); where != "" {
				headerParts = append(headerParts, "["+where+"]")
			}
		}
		if link != "" {
			headerParts = append(headerParts, link)
		}
		if err := writeLine(writer, strings.Join(headerParts, "  ")); err != nil {
			return err
		}
		body := messageTextAndMediaForHumanOutput(
			messageRecord.GetMessageText(),
			messageRecord.GetMessageMedia(),
		)
		if body != "" {
			if err := writeLine(writer, body); err != nil {
				return err
			}
		}
		if canonicalRef := strings.TrimSpace(messageRecord.GetCanonicalRecordReference().GetCanonicalArchiveRecordReference()); canonicalRef != "" {
			if mediaPath := strings.TrimSpace(mediaPathsByCanonicalRecordReference[canonicalRef]); mediaPath != "" {
				if err := writeLine(writer, "Media: "+mediaPath); err != nil {
					return err
				}
			}
		}
		if index+1 < len(messageRecords) {
			if err := writeLine(writer, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

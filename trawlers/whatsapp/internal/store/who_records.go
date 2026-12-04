package store

import (
	"context"
	"sort"
	"strings"
	"time"
)

type whoCandidateBuilder struct {
	key             string
	names           map[string]*whoNameEvidence
	identifiers     map[string]string
	participantKeys map[string]string
	lastSeen        time.Time
	messages        int
}

type whoNameEvidence struct {
	value       string
	contactFull bool
	pushCount   int
}

func (s *Store) whoCandidateRecords(ctx context.Context) ([]whoCandidateRecord, error) {
	s.whoMu.Lock()
	if s.whoRecordsReady {
		cached := s.whoRecordsCache
		s.whoMu.Unlock()
		return cached, nil
	}
	s.whoMu.Unlock()

	records, err := s.readWhoCandidateRecords(ctx)
	if err != nil {
		return nil, err
	}

	s.whoMu.Lock()
	s.whoRecordsCache = records
	s.whoRecordsReady = true
	s.whoMu.Unlock()
	return records, nil
}

// readWhoCandidateRecords resolves participant aliases and message activity in
// Go using in-memory contact/chat maps and a single grouped pass over messages,
// avoiding the unindexed OR-join across contacts and messages.
func (s *Store) readWhoCandidateRecords(ctx context.Context) ([]whoCandidateRecord, error) {
	builders := map[string]*whoCandidateBuilder{}

	contactByAlias, err := s.loadContactsIntoWhoBuilders(ctx, builders)
	if err != nil {
		return nil, err
	}
	directChatJIDs, err := s.loadChatsIntoWhoBuilders(ctx, builders, contactByAlias)
	if err != nil {
		return nil, err
	}
	if err := s.loadGroupParticipantsIntoWhoBuilders(ctx, builders, contactByAlias); err != nil {
		return nil, err
	}
	if err := s.loadMessageAggregatesIntoWhoBuilders(ctx, builders, contactByAlias, directChatJIDs); err != nil {
		return nil, err
	}

	records := make([]whoCandidateRecord, 0, len(builders))
	for _, builder := range builders {
		if builder.messages == 0 {
			continue
		}
		identifiers := sortedValues(builder.identifiers)
		participantKeys := sortedValues(builder.participantKeys)
		names := builder.nameValues()
		who := chooseWhoName(builder.names, identifiers)
		if who == "" || len(participantKeys) == 0 {
			continue
		}
		records = append(records, whoCandidateRecord{
			WhoCandidate: WhoCandidate{
				Who:             who,
				Identifiers:     identifiers,
				LastSeen:        builder.lastSeen,
				Messages:        builder.messages,
				ParticipantKeys: participantKeys,
			},
			aliases: uniqueStrings(names),
		})
	}
	sort.SliceStable(records, func(i, j int) bool {
		if !records[i].LastSeen.Equal(records[j].LastSeen) {
			return records[i].LastSeen.After(records[j].LastSeen)
		}
		if records[i].Messages != records[j].Messages {
			return records[i].Messages > records[j].Messages
		}
		return strings.ToLower(records[i].Who) < strings.ToLower(records[j].Who)
	})
	return records, nil
}

func (s *Store) PersonIdentitiesWithMessageActivityForPeopleSnapshot(
	ctx context.Context,
) ([]WhoCandidate, error) {
	records, err := s.whoCandidateRecords(ctx)
	if err != nil {
		return nil, err
	}
	candidates := make([]WhoCandidate, 0, len(records))
	for _, record := range records {
		candidates = append(candidates, record.WhoCandidate)
	}
	return candidates, nil
}

func resolveContactJID(contactByAlias map[string]string, rawJID string) string {
	if canonical, ok := contactByAlias[rawJID]; ok {
		return canonical
	}
	return rawJID
}

func (s *Store) loadContactsIntoWhoBuilders(
	ctx context.Context,
	builders map[string]*whoCandidateBuilder,
) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `
select
	coalesce(jid, ''),
	coalesce(phone, ''),
	coalesce(full_name, ''),
	coalesce(first_name, ''),
	coalesce(last_name, ''),
	coalesce(business_name, ''),
	coalesce(username, ''),
	coalesce(lid, '')
from contacts`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	contactByAlias := map[string]string{}
	for rows.Next() {
		var jid, phone, fullName, firstName, lastName, businessName, username, lid string
		if err := rows.Scan(&jid, &phone, &fullName, &firstName, &lastName, &businessName, &username, &lid); err != nil {
			return nil, err
		}
		if strings.TrimSpace(jid) == "" {
			continue
		}
		if _, exists := contactByAlias[jid]; !exists {
			contactByAlias[jid] = jid
		}
		if strings.TrimSpace(lid) != "" {
			if _, exists := contactByAlias[lid]; !exists {
				contactByAlias[lid] = jid
			}
			lidAt := lid + "@lid"
			if _, exists := contactByAlias[lidAt]; !exists {
				contactByAlias[lidAt] = jid
			}
		}

		key := "jid:" + jid
		b := whoBuilder(builders, key)
		b.addParticipantKey(key)
		b.addIdentifier(jid)
		if strings.TrimSpace(phone) != "" {
			b.addIdentifier(phone)
		}
		if strings.TrimSpace(username) != "" {
			b.addIdentifier(username)
			if strings.HasPrefix(username, "@") {
				b.addIdentifier(username)
			} else {
				b.addIdentifier("@" + username)
			}
		}
		if strings.TrimSpace(lid) != "" {
			b.addIdentifier(lid)
			b.addIdentifier(lid + "@lid")
		}
		if strings.TrimSpace(fullName) != "" {
			b.addName(fullName, "contact_full")
		}
		if strings.TrimSpace(businessName) != "" {
			b.addName(businessName, "other")
		}
		if combined := strings.TrimSpace(firstName + " " + lastName); combined != "" {
			b.addName(combined, "other")
		}
	}
	return contactByAlias, rows.Err()
}

func (s *Store) loadChatsIntoWhoBuilders(
	ctx context.Context,
	builders map[string]*whoCandidateBuilder,
	contactByAlias map[string]string,
) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `select coalesce(jid, ''), coalesce(kind, ''), coalesce(name, '') from chats`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	directChatJIDs := map[string]bool{}
	for rows.Next() {
		var jid, kind, name string
		if err := rows.Scan(&jid, &kind, &name); err != nil {
			return nil, err
		}
		if kind == "group" || strings.TrimSpace(jid) == "" {
			continue
		}
		directChatJIDs[jid] = true
		canonicalJID := resolveContactJID(contactByAlias, jid)
		key := "jid:" + canonicalJID
		b := whoBuilder(builders, key)
		b.addParticipantKey(key)
		b.addIdentifier(jid)
		if strings.TrimSpace(name) != "" {
			b.addName(name, "other")
		}
	}
	return directChatJIDs, rows.Err()
}

func (s *Store) loadGroupParticipantsIntoWhoBuilders(
	ctx context.Context,
	builders map[string]*whoCandidateBuilder,
	contactByAlias map[string]string,
) error {
	rows, err := s.db.QueryContext(ctx, `select coalesce(user_jid, ''), coalesce(contact_name, '') from group_participants where trim(user_jid) <> ''`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var userJID, contactName string
		if err := rows.Scan(&userJID, &contactName); err != nil {
			return err
		}
		canonicalJID := resolveContactJID(contactByAlias, userJID)
		key := "jid:" + canonicalJID
		b := whoBuilder(builders, key)
		b.addParticipantKey(key)
		b.addIdentifier(userJID)
		if strings.TrimSpace(contactName) != "" {
			b.addName(contactName, "other")
		}
	}
	return rows.Err()
}

func (s *Store) loadMessageAggregatesIntoWhoBuilders(
	ctx context.Context,
	builders map[string]*whoCandidateBuilder,
	contactByAlias map[string]string,
	directChatJIDs map[string]bool,
) error {
	query := `
select
	coalesce(m.chat_jid, ''),
	coalesce(m.sender_jid, ''),
	coalesce(m.sender_name, ''),
	m.from_me,
	case when not (` + providerNativeSystemMetadataMessageSQLPredicate + `) then 1 else 0 end as is_non_system,
	count(*),
	max(m.ts)
from messages m
group by m.chat_jid, m.sender_jid, m.sender_name, m.from_me, is_non_system`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var chatJID, senderJID, senderName string
		var fromMe, isNonSystem, cnt int
		var maxTS int64
		if err := rows.Scan(&chatJID, &senderJID, &senderName, &fromMe, &isNonSystem, &cnt, &maxTS); err != nil {
			return err
		}
		seen := fromUnix(maxTS)
		trimmedSenderJID := strings.TrimSpace(senderJID)
		trimmedSenderName := strings.TrimSpace(senderName)

		var senderKey string
		if trimmedSenderJID != "" {
			senderKey = "jid:" + resolveContactJID(contactByAlias, senderJID)
		} else if trimmedSenderName != "" {
			senderKey = "sender:" + trimmedSenderName
		}

		if fromMe != 0 {
			owner := whoBuilder(builders, ownerWhoKey)
			owner.addParticipantKey(ownerWhoKey)
			owner.addName("me", "owner")
			owner.addIdentifier("me")
			if trimmedSenderJID != "" {
				b := whoBuilder(builders, senderKey)
				b.addParticipantKey(senderKey)
				b.addIdentifier(senderJID)
			}
			if isNonSystem != 0 {
				owner.addActivity(cnt, seen)
			}
		} else {
			if senderKey != "" {
				b := whoBuilder(builders, senderKey)
				b.addParticipantKey(senderKey)
				if trimmedSenderName != "" {
					b.addNameCount(senderName, "push", cnt)
				}
				if trimmedSenderJID != "" {
					b.addIdentifier(senderJID)
				}
				if isNonSystem != 0 {
					b.addActivity(cnt, seen)
				}
			}
		}

		if isNonSystem != 0 && directChatJIDs[chatJID] {
			chatKey := "jid:" + resolveContactJID(contactByAlias, chatJID)
			if fromMe != 0 || senderKey != chatKey {
				b := whoBuilder(builders, chatKey)
				b.addParticipantKey(chatKey)
				b.addActivity(cnt, seen)
			}
		}
	}
	return rows.Err()
}

func whoBuilder(builders map[string]*whoCandidateBuilder, key string) *whoCandidateBuilder {
	key = strings.TrimSpace(key)
	if builder, ok := builders[key]; ok {
		return builder
	}
	builder := &whoCandidateBuilder{
		key:             key,
		names:           map[string]*whoNameEvidence{},
		identifiers:     map[string]string{},
		participantKeys: map[string]string{},
	}
	builders[key] = builder
	return builder
}

func (b *whoCandidateBuilder) addParticipantKey(participantKey string) {
	if value := normalizeWhoIdentity(participantKey); value != "" {
		b.participantKeys[strings.ToLower(value)] = value
	}
}

func (b *whoCandidateBuilder) addIdentifier(identifier string) {
	if value := normalizeWhoIdentifier(identifier); value != "" {
		b.identifiers[strings.ToLower(value)] = value
	}
}

func (b *whoCandidateBuilder) addActivity(count int, lastSeen time.Time) {
	b.messages += count
	if b.lastSeen.IsZero() || lastSeen.After(b.lastSeen) {
		b.lastSeen = lastSeen
	}
}

func (b *whoCandidateBuilder) addName(value, kind string) {
	b.addNameCount(value, kind, 1)
}

func (b *whoCandidateBuilder) addNameCount(value, kind string, count int) {
	value = normalizeWhoIdentity(value)
	if value == "" {
		return
	}
	key := strings.ToLower(value)
	evidence, ok := b.names[key]
	if !ok {
		evidence = &whoNameEvidence{value: value}
		b.names[key] = evidence
	}
	switch kind {
	case "contact_full":
		evidence.contactFull = true
	case "push":
		evidence.pushCount += count
	}
}

func (b *whoCandidateBuilder) nameValues() []string {
	return sortedWhoNameValues(b.names)
}

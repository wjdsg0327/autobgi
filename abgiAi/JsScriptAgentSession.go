package abgiAi

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	jsScriptAgentSessionTTL  = 30 * time.Minute
	maxJsScriptAgentSessions = 128
)

var jsScriptConversationIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]*$`)

type jsScriptAgentSessionEntry struct {
	scriptName string
	index      *jsScriptAgentIndex
	lastUsed   time.Time
	ready      chan struct{}
	buildErr   error
}

type jsScriptAgentSessionStore struct {
	mu          sync.Mutex
	sessions    map[string]*jsScriptAgentSessionEntry
	ttl         time.Duration
	maxSessions int
	now         func() time.Time
	buildIndex  func(string) (*jsScriptAgentIndex, error)
}

var defaultJsScriptAgentSessions = newJsScriptAgentSessionStore(
	jsScriptAgentSessionTTL,
	maxJsScriptAgentSessions,
	buildJsScriptAgentIndex,
)

func newJsScriptAgentSessionStore(
	ttl time.Duration,
	maxSessions int,
	buildIndex func(string) (*jsScriptAgentIndex, error),
) *jsScriptAgentSessionStore {
	if ttl <= 0 {
		ttl = jsScriptAgentSessionTTL
	}
	if maxSessions <= 0 {
		maxSessions = maxJsScriptAgentSessions
	}
	if buildIndex == nil {
		buildIndex = buildJsScriptAgentIndex
	}
	return &jsScriptAgentSessionStore{
		sessions:    make(map[string]*jsScriptAgentSessionEntry),
		ttl:         ttl,
		maxSessions: maxSessions,
		now:         time.Now,
		buildIndex:  buildIndex,
	}
}

func validateJsScriptConversationID(conversationID string) error {
	if conversationID == "" {
		return errors.New("conversationId 不能为空")
	}
	if conversationID != strings.TrimSpace(conversationID) {
		return errors.New("conversationId 不能包含首尾空白")
	}
	if len(conversationID) < 8 || len(conversationID) > 128 {
		return errors.New("conversationId 长度必须在 8 到 128 个字符之间")
	}
	if !jsScriptConversationIDPattern.MatchString(conversationID) {
		return errors.New("conversationId 只能包含英文字母、数字、点、下划线、冒号和连字符")
	}
	return nil
}

func (store *jsScriptAgentSessionStore) GetOrCreate(
	ctx context.Context,
	conversationID string,
	scriptName string,
) (*jsScriptAgentIndex, error) {
	if err := validateJsScriptConversationID(conversationID); err != nil {
		return nil, err
	}
	if err := validateJsScriptAgentName(scriptName); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	now := store.now()
	store.mu.Lock()
	store.cleanupExpiredLocked(now)
	if entry, ok := store.sessions[conversationID]; ok {
		if entry.scriptName != scriptName {
			store.mu.Unlock()
			return nil, errors.New("conversationId 已绑定到其他脚本，请重新打开脚本 AI")
		}
		entry.lastUsed = now
		ready := entry.ready
		store.mu.Unlock()

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ready:
			if entry.buildErr != nil {
				return nil, entry.buildErr
			}
			return entry.index, nil
		}
	}

	if len(store.sessions) >= store.maxSessions && !store.evictOldestCompletedLocked() {
		store.mu.Unlock()
		return nil, errors.New("脚本 AI 会话过多，请关闭其他对话后重试")
	}
	entry := &jsScriptAgentSessionEntry{
		scriptName: scriptName,
		lastUsed:   now,
		ready:      make(chan struct{}),
	}
	store.sessions[conversationID] = entry
	store.mu.Unlock()

	index, buildErr := store.buildIndex(scriptName)

	store.mu.Lock()
	entry.index = index
	entry.buildErr = buildErr
	entry.lastUsed = store.now()
	if buildErr != nil {
		if current, ok := store.sessions[conversationID]; ok && current == entry {
			delete(store.sessions, conversationID)
		}
	}
	close(entry.ready)
	store.mu.Unlock()

	if buildErr != nil {
		return nil, buildErr
	}
	return index, nil
}

func (store *jsScriptAgentSessionStore) Delete(conversationID string) error {
	if err := validateJsScriptConversationID(conversationID); err != nil {
		return err
	}
	store.mu.Lock()
	delete(store.sessions, conversationID)
	store.mu.Unlock()
	return nil
}

func (store *jsScriptAgentSessionStore) cleanupExpiredLocked(now time.Time) {
	for conversationID, entry := range store.sessions {
		if !channelClosed(entry.ready) {
			continue
		}
		if now.Sub(entry.lastUsed) >= store.ttl {
			delete(store.sessions, conversationID)
		}
	}
}

func (store *jsScriptAgentSessionStore) evictOldestCompletedLocked() bool {
	oldestID := ""
	var oldestTime time.Time
	for conversationID, entry := range store.sessions {
		if !channelClosed(entry.ready) {
			continue
		}
		if oldestID == "" || entry.lastUsed.Before(oldestTime) {
			oldestID = conversationID
			oldestTime = entry.lastUsed
		}
	}
	if oldestID == "" {
		return false
	}
	delete(store.sessions, oldestID)
	return true
}

func channelClosed(channel <-chan struct{}) bool {
	select {
	case <-channel:
		return true
	default:
		return false
	}
}

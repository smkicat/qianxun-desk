package dutyandroid

import (
	"crypto/rand"
	"sync"
)

// Only a notification emitted in the current login may navigate to a chat.
// The caller still has to fetch the conversation under its current permissions.
type notificationTargets struct {
	mu     sync.Mutex
	byChat map[int64]string
}

func (n *notificationTargets) add(chat int64) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.byChat == nil {
		n.byChat = make(map[int64]string)
	}
	if key := n.byChat[chat]; key != "" {
		return key
	}
	key := rand.Text()
	n.byChat[chat] = key
	return key
}

func (n *notificationTargets) take(key string) (int64, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for chat, expected := range n.byChat {
		if key == expected {
			delete(n.byChat, chat)
			return chat, true
		}
	}
	return 0, false
}

func (n *notificationTargets) remove(chat int64) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	key := n.byChat[chat]
	delete(n.byChat, chat)
	return key
}

func (n *notificationTargets) reset() {
	n.mu.Lock()
	defer n.mu.Unlock()
	clear(n.byChat)
}

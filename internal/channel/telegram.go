package channel

import (
	"net/url"
	"unicode/utf16"
)

type telegram struct {
	BotToken string `json:"bot_token"`
	ChatID   string `json:"chat_id"`
	TopicID  string `json:"topic_id"`
}

func (c *telegram) send(m Message) error {
	if missing(c.BotToken, c.ChatID) {
		return ErrConfig
	}
	text := m.Title + ": " + m.Content
	// Count UTF-16 units and keep the newest part without splitting a surrogate pair.
	const mark = "[...]\n"
	if len(text) > 4096 {
		units := utf16.Encode([]rune(text))
		if len(units) > 4096 {
			start := len(units) - (4096 - len(mark))
			if units[start] >= 0xDC00 && units[start] <= 0xDFFF {
				start++
			}
			text = mark + string(utf16.Decode(units[start:]))
		}
	}
	body := map[string]string{"chat_id": c.ChatID, "text": text}
	if c.TopicID != "" {
		body["message_thread_id"] = c.TopicID
	}
	var r struct{ OK bool }
	if err := m.post("https://api.telegram.org/bot"+url.PathEscape(c.BotToken)+"/sendMessage", body, nil, &r); err != nil {
		return err
	}
	if !r.OK {
		return errRejected
	}
	return nil
}

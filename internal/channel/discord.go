package channel

import (
	"net/http"
	"net/url"
)

type discord struct {
	BotToken string `json:"bot_token"`
	UserID   string `json:"user_id"`
}

func (c *discord) send(m Message) error {
	if missing(c.BotToken, c.UserID) {
		return ErrConfig
	}
	const api = "https://discord.com/api/v9"
	headers := http.Header{"Authorization": {"Bot " + c.BotToken}, "User-Agent": {"DiscordBot"}}
	var channel struct{ ID string }
	if err := m.post(api+"/users/@me/channels", map[string]string{"recipient_id": c.UserID}, headers, &channel); err != nil {
		return err
	}
	if channel.ID == "" {
		return errRejected
	}
	return m.post(api+"/channels/"+url.PathEscape(channel.ID)+"/messages", map[string]string{"content": m.Content}, headers, nil)
}

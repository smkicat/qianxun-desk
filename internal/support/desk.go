// Package support contains the AgentDesk operator contract. All displayed
// identifiers and assignments come from the authenticated server.
package support

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/net/html"
	"net/url"
	"qianxun/deskclient/internal/api"
	"slices"
	"strconv"
	"strings"
	"time"
)

const base = "/api/dashboard/conversation/"

type Tag struct {
	ID       int64
	Name     string
	Children []Tag
}

func Labels(nodes []Tag) []Tag {
	var out []Tag
	for _, t := range nodes {
		out = append(out, Tag{ID: t.ID, Name: t.Name})
		out = append(out, Labels(t.Children)...)
	}
	return out
}

type Conversation struct {
	QianxunUsername                                                                                                                                    string
	ID, CustomerID, CurrentAssigneeID, LastMessageID                                                                                                   int64
	Status, AgentUnreadCount                                                                                                                           int
	CustomerName, QianxunMemberID, CurrentAssigneeName, CurrentTeamName, LastMessageAt, LastActiveAt, LastMessageSummary, WaitingSince, UnrepliedSince string
	CustomerOnline                                                                                                                                     bool
	Tags                                                                                                                                               []Tag
}

func (c Conversation) Name() string {
	if c.QianxunMemberID != "" && strings.TrimSpace(c.QianxunUsername) != "" {
		return c.QianxunUsername
	}
	if strings.TrimSpace(c.CustomerName) != "" {
		return c.CustomerName
	}
	return fmt.Sprintf("访客 #%d", c.ID)
}
func (c Conversation) CanSend(client *api.Client) bool {
	return c.Status == 3 && c.CurrentAssigneeID == client.UserID() && client.Has("conversation.send")
}
func (c Conversation) State() string {
	switch c.Status {
	case 1:
		return "智能接待"
	case 2:
		return "待接入"
	case 3:
		return "处理中"
	case 4:
		return "已关闭"
	}
	return "等待更新"
}

type Page[T any] struct {
	Results []T
	Page    struct{ Page, Limit, Total int }
}
type Asset struct {
	AssetID, Filename, URL, MimeType string
	FileSize                         int64
}
type Message struct {
	ID, ConversationID, SenderID                                                           int64
	ClientMsgID, SenderType, SenderName, MessageType, Content, Payload, SentAt, RecalledAt string
	CustomerRead                                                                           bool
}
type History struct {
	Results []Message
	Cursor  string
	HasMore bool
}
type Operator struct {
	UserID                                    int64
	DisplayName, Username, Nickname, TeamName string
	Status, ServiceStatus                     int
}
type Customer struct {
	CreatedAt, LastActiveAt                   string
	ID                                        int64
	Name, PrimaryMobile, PrimaryEmail, Remark string
	Company                                   struct{ Name string }
}
type QuickReply struct{ Title, Content, GroupName string }
type Notification struct {
	ID, BizID                                  int64
	Title, Content, BizType, ReadAt, CreatedAt string
}
type Pulse struct {
	OnDuty, Paused, CanReceive, Summary bool
	Mode, Handoff                       string
	Waiting, Unreplied, Active          int
	Alerts                              []Alert
}
type Alert struct {
	ID, Kind       string
	ConversationID int64
}
type Device struct {
	ID, Platform             string
	Enabled, Locked, Visible bool
}

func List(c *api.Client, filter, keyword string, page int) (Page[Conversation], error) {
	var p Page[Conversation]
	path := fmt.Sprintf("%sconversations?filter=%s&keyword=%s&page=%d&limit=50", base, url.QueryEscape(filter), url.QueryEscape(keyword), max(1, page))
	err := c.Do(c.Context(), "GET", path, nil, &p)
	return p, err
}
func Detail(c *api.Client, id int64) (Conversation, error) {
	var d Conversation
	err := c.Do(c.Context(), "GET", fmt.Sprintf("%s%d", base, id), nil, &d)
	if err == nil && (d.ID != id || !c.IsAdmin() && d.CurrentAssigneeID != c.UserID() && d.Status != 2) {
		return Conversation{}, api.ErrAccess
	}
	return d, err
}
func Messages(c *api.Client, id int64, cursor string) (History, error) {
	var h History
	err := c.Do(c.Context(), "GET", fmt.Sprintf("%smessage_list?conversationId=%d&cursor=%s&limit=40", base, id, url.QueryEscape(cursor)), nil, &h)
	return h, err
}
func MergeMessages(older, newer []Message) []Message {
	index := make(map[int64]int, len(older))
	res := slices.Clone(older)
	for i, m := range res {
		index[m.ID] = i
	}
	for _, m := range newer {
		if i, ok := index[m.ID]; ok {
			res[i] = m
			continue
		}
		index[m.ID] = len(res)
		res = append(res, m)
	}
	return res
}

func Report(ctx context.Context, c *api.Client, d Device, disconnect bool) (Pulse, error) {
	var state Pulse
	err := c.Do(ctx, "POST", "/api/dashboard/reception/pulse", map[string]any{
		"deviceId": d.ID, "platform": d.Platform, "enabled": d.Enabled, "visible": d.Visible, "locked": d.Locked, "disconnect": disconnect,
	}, &state)
	return state, err
}
func ChangeDuty(c *api.Client, on, keep bool) (Pulse, error) {
	var state Pulse
	err := c.Do(c.Context(), "POST", "/api/dashboard/reception/duty", map[string]bool{"onDuty": on, "keep": keep}, &state)
	return state, err
}
func Action(c *api.Client, id int64, name string, p map[string]any) error {
	if p == nil {
		p = make(map[string]any)
	}
	p["conversationId"] = id
	return c.Do(c.Context(), "POST", base+name, p, nil)
}

type Outgoing struct {
	ConversationID                                int64
	ClientMsgID, Kind, Content, Filename, AssetID string
	File                                          []byte
}

func Draft(id int64, text string) Outgoing {
	return Outgoing{ConversationID: id, ClientMsgID: "desk_" + rand.Text(), Kind: "text", Content: strings.TrimSpace(text)}
}
func Send(c *api.Client, m Outgoing) (Outgoing, error) {
	if m.ConversationID <= 0 || m.ClientMsgID == "" {
		return m, api.ErrInvalid
	}
	payload := ""
	if m.Kind == "image" || m.Kind == "attachment" {
		if m.AssetID == "" {
			var a Asset
			err := c.Upload(c.Context(), base+"upload_"+m.Kind, map[string]string{"conversationId": strconv.FormatInt(m.ConversationID, 10)}, m.Filename, m.File, &a)
			if err != nil {
				return m, err
			}
			if a.AssetID == "" {
				return m, api.ErrInvalid
			}
			m.AssetID = a.AssetID
			m.File = nil
		}
		data, _ := json.Marshal(map[string]string{"assetId": m.AssetID})
		payload = string(data)
	} else if m.Content == "" {
		return m, errors.New("请先输入回复")
	}
	err := Action(c, m.ConversationID, "send_message", map[string]any{"messageType": m.Kind, "content": m.Content, "payload": payload, "clientMsgId": m.ClientMsgID})
	return m, err
}

// Render only text and references to signed images. No browser or HTML is executed.
func Body(m Message) (string, []Asset) {
	if m.RecalledAt != "" {
		return "消息已撤回", nil
	}
	if m.MessageType == "image" || m.MessageType == "attachment" {
		var a Asset
		if json.Unmarshal([]byte(m.Payload), &a) != nil {
			return "附件不可用", nil
		}
		if a.Filename == "" {
			a.Filename = m.Content
		}
		return "", []Asset{a}
	}
	if m.MessageType != "html" {
		return m.Content, nil
	}
	z := html.NewTokenizer(strings.NewReader(m.Content))
	var body strings.Builder
	var assets []Asset
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		switch kind {
		case html.TextToken:
			body.Write(z.Text())
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			t := z.Token()
			if t.Data == "br" || kind == html.EndTagToken && (t.Data == "p" || t.Data == "div" || t.Data == "li") {
				body.WriteByte('\n')
			}
			if t.Data == "img" && kind != html.EndTagToken {
				a := Asset{MimeType: "image/*", Filename: "图片"}
				for _, v := range t.Attr {
					switch v.Key {
					case "src":
						a.URL = v.Val
					case "data-asset-id":
						a.AssetID = v.Val
					case "alt":
						if v.Val != "" {
							a.Filename = v.Val
						}
					}
				}
				if len(assets) < 16 {
					assets = append(assets, a)
				}
			}
		}
	}
	return strings.TrimSpace(body.String()), assets
}

func Clock(raw string) string {
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.DateTime, raw)
	if err != nil {
		t, err = time.Parse(time.RFC3339, raw)
	}
	if err != nil {
		return raw
	}
	return t.Format("2006-01-02 15:04")
}
func Waiting(raw string, now time.Time) string {
	if raw == "" {
		return ""
	}
	t, err := time.ParseInLocation(time.DateTime, raw, time.FixedZone("CST", 8*3600))
	if err != nil {
		t, err = time.Parse(time.RFC3339, raw)
	}
	if err != nil {
		return ""
	}
	seconds := max(0, int(now.Sub(t).Seconds()))
	if seconds < 60 {
		return fmt.Sprintf("等待 %d 秒", seconds)
	}
	return fmt.Sprintf("等待 %d 分钟", seconds/60)
}

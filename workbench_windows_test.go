package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"qianxun/deskclient/internal/api"
	"qianxun/deskclient/internal/support"
)

type sampleServer func(*http.Request) (*http.Response, error)

func (s sampleServer) RoundTrip(r *http.Request) (*http.Response, error) { return s(r) }

func recordWindow(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	path := os.Getenv("QX_NATIVE_WINDOW_TEST_DIR")
	if path == "" {
		return
	}
	f, err := os.Create(filepath.Join(path, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestNativeLogin(t *testing.T) {
	for _, size := range [][2]float32{{390, 810}, {1280, 800}} {
		a := new(application)
		tt := ui.NewTester(a.draw, size[0], size[1])
		if err := tt.Click("登录工作台"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		if !tt.HasText("请输入账号和密码") {
			t.Fatal(tt.Texts())
		}
		recordWindow(t, tt, fmt.Sprintf("login-%.0f", size[0]))
		tt.Close()
	}
}
func TestAssignedChat(t *testing.T) {
	for _, width := range []float32{390, 1260, 1150, 360} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			t.Setenv("AppData", t.TempDir())
			const id = 91
			accepted := make(chan support.Message, 1)
			convo := support.Conversation{ID: id, CustomerID: 42, CurrentAssigneeID: 5, QianxunMemberID: "123456", CustomerName: "客户示例", Status: 3, LastMessageAt: "2026-12-24 09:15:06", LastMessageSummary: "如何创建密钥？", CustomerOnline: true}
			convo.QianxunUsername = "千寻示例账号"
			server := sampleServer(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host != "chat.qianxunjuhe.com" {
					return nil, fmt.Errorf("wrong host")
				}
				var data any
				path := req.URL.Path
				if path != "/api/auth/login" && req.Header.Get("Authorization") != "Bearer test-only" {
					return nil, fmt.Errorf("no auth")
				}
				switch path {
				case "/api/auth/login":
					permissions := []string{"conversation.view", "conversation.send", "ticket.create", "quickReply.view", "conversation.transfer", "conversation.close"}
					if width != 360 {
						permissions = append(permissions, "customer.view")
					}
					data = map[string]any{"accessToken": "test-only", "user": map[string]any{"id": 5, "nickname": "测试坐席"}, "permissions": permissions}
				case "/api/dashboard/customer/42":
					data = support.Customer{ID: 42, Name: "客户示例", Remark: "优先用文字回复", CreatedAt: "2026-12-20 15:00:00"}
				case "/api/dashboard/conversation/conversations":
					data = map[string]any{"results": []support.Conversation{convo}}
				case "/api/dashboard/conversation/91":
					data = convo
				case "/api/dashboard/conversation/message_list":
					data = map[string]any{"results": []support.Message{
						{ID: 1, SenderType: "system", MessageType: "text", Content: "您好，请描述您遇到的问题。", SentAt: "2026-12-23 15:07:02"},
						{ID: 2, SenderType: "customer", MessageType: "html", Content: "<p>如何创建密钥？</p>", SentAt: "2026-12-23 15:18:06"},
						{ID: 3, SenderType: "agent", SenderID: 5, SenderName: "千寻客服", CustomerRead: true, MessageType: "text", Content: "您好，我来帮您。", SentAt: convo.LastMessageAt},
					}}
				case "/api/dashboard/conversation/send_message":
					var m support.Message
					if err := json.NewDecoder(req.Body).Decode(&m); err != nil {
						return nil, err
					}
					accepted <- m
				case "/api/dashboard/reception/pulse":
					data = map[string]any{"onDuty": true, "canReceive": true, "mode": "manual"}
				default:
					return nil, fmt.Errorf("unexpected path %s", path)
				}
				raw, err := json.Marshal(map[string]any{"success": true, "data": data})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, err
			})
			c, _, err := (api.Gateway{Transport: server}).SignIn(context.Background(), "agent", "example")
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			a := new(application)
			tt := ui.NewTester(a.draw, width, 810)
			defer tt.Close()
			d := a.session(c)
			d.prefs.SendKey = preferredSendKey("", width < 760)
			if width == 360 {
				d.prefs.SendKey = preferredSendKey(sendEnter, true)
			}
			a.login.Set(d)
			d.pulseReady.Set(true)
			d.duty.Set(support.Pulse{Mode: "manual", OnDuty: true, CanReceive: true, Active: 1, Unreplied: 1})
			d.online.Set(true)
			d.list.Set(&support.Page[support.Conversation]{Results: []support.Conversation{convo}})
			tt.Frame()
			if !tt.HasExactText("2026-12-24 09:15") {
				t.Fatal("missing date in conversation list", tt.Texts())
			}
			recordWindow(t, tt, fmt.Sprintf("inbox-%.0f", width))
			if width == 1150 {
				if err := tt.Click("设置"); err != nil {
					t.Fatal(err)
				}
				if err := tt.Click("Ctrl + Enter 发送"); err != nil {
					t.Fatal(err, tt.Texts())
				}
				if readPrefs(5).SendKey != sendCtrl {
					t.Fatal("shortcut did not persist")
				}
				recordWindow(t, tt, "send-settings")
				d.back()
				tt.Frame()
			}
			if err := tt.Click("千寻示例账号"); err != nil {
				t.Fatal(err, tt.Texts())
			}
			deadline := time.Now().Add(4 * time.Second)
			for !d.ready.Peek() && time.Now().Before(deadline) {
				runtime.Gosched()
				tt.Frame()
			}
			tt.Frame()
			if !d.ready.Peek() || !tt.HasText("如何创建密钥？") {
				t.Fatal(tt.Texts())
			}
			if !tt.HasExactText("ID 123456") {
				t.Fatal("missing platform ID", tt.Texts())
			}
			for _, text := range []string{"2026-12-23 15:07", "2026-12-23 15:18", "2026-12-24 09:15", "已读", "撤回"} {
				if !tt.HasExactText(text) {
					t.Fatal("missing message metadata", text, tt.Texts())
				}
			}
			d.drafts[id].Set("未发草稿")
			tt.Frame()
			if err := tt.Click("查看客户详情"); err != nil {
				t.Fatal(err, tt.Texts())
			}
			deadline = time.Now().Add(3 * time.Second)
			for width != 360 && !tt.HasText("优先用文字回复") && time.Now().Before(deadline) {
				runtime.Gosched()
				tt.Frame()
			}
			if !tt.HasText("客户详情") || !tt.HasText("千寻示例账号") || !tt.HasText("复制用户名") || tt.HasText("优先用文字回复") != (width != 360) {
				t.Fatal(tt.Texts())
			}
			recordWindow(t, tt, fmt.Sprintf("profile-%.0f", width))
			if err := tt.Click("返回"); err != nil {
				t.Fatal(err)
			}
			if d.drafts[id].Peek() != "未发草稿" || d.active.Peek() != id {
				t.Fatal("lost draft or selection")
			}
			d.drafts[id].Set("")
			tt.Frame()
			if err := tt.Click("回复内容"); err != nil {
				t.Fatal(err, tt.Texts())
			}
			tt.Type("请进入控制台，")
			if width == 1260 {
				tt.Compose("xuan", 4)
				tt.Key(0, ui.KeyEnter)
				if d.mutating.Peek() || len(accepted) > 0 {
					t.Fatal("sent while composing")
				}
				tt.Compose("", 0)
				d.drafts[id].Set("请进入控制台，")
				tt.Frame()
			}
			if width == 1260 || width == 360 {
				tt.Key(ui.Shift, ui.KeyEnter)
			} else {
				tt.Key(0, ui.KeyEnter)
			}
			if d.drafts[id].Peek() != "请进入控制台，\n" || d.mutating.Peek() {
				t.Fatal("newline submitted or was lost", d.drafts[id].Peek())
			}
			tt.Type("选择 API 密钥。")
			recordWindow(t, tt, fmt.Sprintf("chat-%.0f", width))
			switch width {
			case 390:
				if err := tt.Click("发送"); err != nil {
					t.Fatal(err, tt.Texts())
				}
			case 1150:
				tt.Key(ui.Ctrl, ui.KeyEnter)
			default:
				tt.Key(0, ui.KeyEnter)
			}
			select {
			case m := <-accepted:
				if m.ConversationID != 91 || m.ClientMsgID == "" || m.Content != "请进入控制台，\n选择 API 密钥。" {
					t.Fatalf("message contract mismatch: %#v", m)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("reply was not sent", tt.Texts())
			}
		})
	}
}

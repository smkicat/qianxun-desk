// QianxunDesk is the native operator workspace. It shares no server packages.
package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"qianxun/deskclient/internal/api"
	"qianxun/deskclient/internal/realtime"
	"qianxun/deskclient/internal/support"
)

//go:embed tray.png
var icon []byte

const version = "0.1.3"
const mobile = runtime.GOOS == "android" || runtime.GOOS == "ios"

type application struct {
	window          *mygo.Window
	view            *ui.Context
	login           *ui.Signal[*desk]
	errorText       *ui.Signal[string]
	busy            *ui.Signal[bool]
	locked, focused bool
}

type preferences struct {
	DeviceID               string
	SendKey                string
	Enabled, Silent, Voice bool
	Volume                 int
}

func preferencesPath(user int64) string {
	root, err := os.UserConfigDir()
	if err != nil || root == "" {
		return ""
	}
	return filepath.Join(root, "QianxunDesk", fmt.Sprintf("settings-%d.json", user))
}
func readPrefs(user int64) preferences {
	p := preferences{Enabled: runtime.GOOS != "android", Volume: 65}
	if raw, err := os.ReadFile(preferencesPath(user)); err == nil {
		_ = json.Unmarshal(raw, &p)
	}
	if len(p.DeviceID) < 8 {
		p.DeviceID = rand.Text()
	}
	p.Volume = min(100, max(0, p.Volume))
	p.SendKey = preferredSendKey(p.SendKey, mobile)
	if runtime.GOOS == "android" {
		p.Enabled = false
	}
	return p
}

type desk struct {
	*application
	c                                       *api.Client
	prefs                                   preferences
	section, notice, filter, search, dialog *ui.Signal[string]
	online, mutating, pulseReady            *ui.Signal[bool]
	prefsRev                                *ui.Signal[int]
	duty                                    *ui.Signal[support.Pulse]
	list                                    *ui.Signal[*support.Page[support.Conversation]]
	active                                  *ui.Signal[int64]
	detail                                  *ui.Signal[support.Conversation]
	messages                                *ui.Signal[*support.History]
	customer                                *ui.Signal[support.Customer]
	drafts                                  map[int64]*ui.Signal[string]
	retry                                   *ui.Signal[*support.Outgoing]
	clock                                   *ui.Signal[time.Time]
	ready, loading                          *ui.Signal[bool]
	chosen                                  *support.Outgoing
	page                                    int
	listSeq, threadSeq, noticeSeq           int
	pulsePending, pulseAgain                bool
	seen                                    map[string]time.Time
	dirty, mobileStopping                   bool
	staff                                   []support.Operator
	replies                                 []support.QuickReply
	tags                                    []support.Tag
	libraryRev                              *ui.Signal[int]
	image                                   *ui.Signal[*ui.Bitmap]
	routePending                            int64
}

func main() {
	a := new(application)
	if !a.setup() {
		return
	}
	mygo.App.WhenReady(func() {
		a.window = mygo.NewWindow(mygo.WindowOptions{Title: "千寻客服", Width: 1250, Height: 825, MinWidth: 370, MinHeight: 560, StateKey: "desk", Content: ui.View(a.draw)})
		a.attach()
	})
	if err := mygo.App.Run(); err != nil {
		os.Exit(1)
	}
}
func (a *application) draw() {
	a.view = ui.Current()
	a.focused = true
	a.login = ui.NewSignal[*desk](nil)
	a.busy = ui.NewSignal(false)
	a.errorText = ui.NewSignal("")
	theme := ui.LightTheme()
	theme.Background = surface
	theme.Surface = paper
	theme.Text = ink
	theme.TextMuted = muted
	theme.Border = line
	theme.Accent = blue
	theme.FontSize = 14
	theme.Radius = 7
	a.view.SetTheme(theme)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Background(surface)).Children(func() {
		ui.DynamicOn(a.login.Get, func(d *desk) {
			if d == nil {
				a.loginForm()
				return
			}
			d.shell()
		})
	})
}

func (a *application) loginForm() {
	name, pass, remember := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(false)
	connect := func(restore bool) {
		if a.busy.Peek() {
			return
		}
		n, p, keep := strings.TrimSpace(name.Peek()), pass.Peek(), remember.Peek()
		if !restore && (n == "" || p == "") {
			a.errorText.Set("请输入账号和密码")
			return
		}
		a.busy.Set(true)
		a.errorText.Set("正在连接…")
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			var c *api.Client
			var token string
			var err error
			if restore {
				token, err = loadToken(ctx)
				if err != nil || token == "" {
					err = errors.New("未找到本机登录，请用账号密码登录")
				} else {
					c, err = api.Restore(ctx, token)
				}
			} else {
				c, token, err = api.SignIn(ctx, n, p)
			}
			if err != nil {
				if errors.Is(err, api.ErrExpired) {
					_ = clearToken(ctx)
				}
				a.view.Post(func() { a.busy.Set(false); a.errorText.Set(err.Error()) })
				return
			}
			if !restore {
				if keep {
					err = saveToken(ctx, token)
				} else {
					_ = clearToken(ctx)
				}
			}
			a.view.Post(func() {
				pass.Set("")
				a.busy.Set(false)
				a.errorText.Set("")
				d := a.session(c)
				a.login.Set(d)
				if err != nil {
					d.tell("未能保存登录，本次会话仍可使用")
				}
				d.start()
			})
		}()
	}
	ui.ScrollView().Style(s.Width(s.Fill), s.Padding(20), s.Align(s.Center), s.Justify(s.Center), s.Background(surface)).Children(func() {
		ui.Column().Style(card, s.Width(s.Fill), s.MaxWidth(400), s.Padding(28), s.Gap(16)).Children(func() {
			ui.Image(logo).Fit(ui.Contain).Style(s.Width(52), s.Height(52))
			ui.Text("千寻客服").Style(title, s.FontSize(26))
			ui.Text("使用千寻聚合客服账号登录").Style(s.TextColor(muted))
			field("账号", name, "输入客服账号")
			ui.Column().Style(full, s.Gap(6)).Children(func() {
				caption("密码")
				ui.TextInput(pass).Password(true).Placeholder("输入密码").OnSubmit(func() { connect(false) }).Label("密码").Style(full, s.Height(40))
			})
			ui.Checkbox(remember, "在此设备安全保存登录")
			ui.Show(func() bool { return a.errorText.Get() != "" }, func() { ui.Text(a.errorText).Style(s.TextColor(warn)) })
			primary("登录工作台").Disabled(a.busy).OnClick(func() { connect(false) }).Style(full, s.Height(42))
			small("恢复已保存的登录").Disabled(a.busy).OnClick(func() { connect(true) }).Style(full, s.Height(38))
			caption("chat.qianxunjuhe.com   ·   " + version)
		})
	})
}

func (a *application) session(c *api.Client) *desk {
	return &desk{application: a, c: c, prefs: readPrefs(c.UserID()),
		prefsRev: ui.NewSignal(0), libraryRev: ui.NewSignal(0), duty: ui.NewSignalFunc(support.Pulse{}, func(a, b support.Pulse) bool { return reflect.DeepEqual(a, b) }), pulseReady: ui.NewSignal(false),
		section: ui.NewSignal("desk"), dialog: ui.NewSignal(""), notice: ui.NewSignal(""), search: ui.NewSignal(""), filter: ui.NewSignal("active"),
		active: ui.NewSignal[int64](0), detail: ui.NewSignalFunc(support.Conversation{}, func(a, b support.Conversation) bool { return reflect.DeepEqual(a, b) }), messages: ui.NewSignal[*support.History](nil),
		list: ui.NewSignal[*support.Page[support.Conversation]](nil), customer: ui.NewSignal(support.Customer{}),
		drafts: make(map[int64]*ui.Signal[string]), online: ui.NewSignal(false), loading: ui.NewSignal(false), ready: ui.NewSignal(false),
		mutating: ui.NewSignal(false), retry: ui.NewSignal[*support.Outgoing](nil),
		clock: ui.NewSignal(time.Now()), seen: make(map[string]time.Time), image: ui.NewSignal[*ui.Bitmap](nil), page: 1}
}
func (d *desk) post(f func()) {
	d.view.Post(func() {
		if d.login.Peek() == d && d.c.Context().Err() == nil {
			f()
		}
	})
}
func (d *desk) start() {
	d.savePreferences()
	d.loadLibrary()
	d.reloadList()
	d.pulse()
	go realtime.Run(d.c, runtime.GOOS, func(connected bool, e realtime.Event) {
		d.post(func() {
			if d.online.Peek() != connected {
				d.online.Set(connected)
				deviceStatus(connected)
			}
			if !connected {
				return
			}
			d.pulse()
			if !d.dirty {
				d.dirty = true
				time.AfterFunc(250*time.Millisecond, func() {
					d.post(func() {
						d.dirty = false
						d.reloadList()
						if id := d.active.Peek(); id > 0 {
							d.reloadThread(id, false)
						}
					})
				})
			}
		})
	})
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		n := 0
		for {
			select {
			case <-d.c.Context().Done():
				d.view.Post(func() {
					if d.login.Peek() == d {
						d.leave(true)
					}
				})
				return
			case now := <-t.C:
				n++
				tick := n
				d.post(func() {
					d.clock.Set(now)
					d.pulse()
					if tick%3 == 0 || !d.online.Peek() {
						d.reloadList()
						if id := d.active.Peek(); id > 0 {
							d.reloadThread(id, false)
						}
					}
				})
				if n%6 == 0 {
					if err := d.c.ReloadProfile(d.c.Context()); err == nil {
						d.post(func() {
							if !d.c.Has("conversation.view") {
								d.closeDialog()
								d.clearSelected()
								clear(d.drafts)
								d.retry.Set(nil)
								d.list.Set(nil)
								d.reloadList()
							}
						})
					}
				}
			}
		}
	}()
}
func (d *desk) leave(expired bool) {
	if d.login.Peek() != d {
		return
	}
	d.login.Set(nil)
	d.errorText.Set("")
	d.busy.Set(true)
	d.resetPlatform()
	device := d.device()
	if expired {
		d.errorText.Set(api.ErrExpired.Error())
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		defer cancel()
		clearErr := clearToken(ctx)
		var err error
		if !expired {
			_, _ = support.Report(ctx, d.c, device, true)
			err = d.c.Logout(ctx)
		} else {
			d.c.Close()
		}
		d.view.Post(func() {
			a := d.application
			a.busy.Set(false)
			if clearErr != nil {
				a.errorText.Set("无法清理系统凭据，请检查设备安全存储")
			}
			if err != nil && !errors.Is(err, api.ErrExpired) {
				a.errorText.Set("已退出本机，请联系主管确认服务器会话已撤销")
			}
		})
	}()
}
func (d *desk) tell(text string) {
	d.noticeSeq++
	seq := d.noticeSeq
	d.notice.Set(text)
	time.AfterFunc(6*time.Second, func() {
		d.post(func() {
			if seq == d.noticeSeq {
				d.notice.Set("")
			}
		})
	})
}
func (d *desk) savePreferences() {
	d.prefsRev.Set(d.prefsRev.Peek() + 1)
	path := preferencesPath(d.c.UserID())
	if path == "" {
		return
	}
	data, _ := json.Marshal(d.prefs)
	if os.MkdirAll(filepath.Dir(path), 0700) == nil {
		_ = os.WriteFile(path, data, 0600)
	}
	d.updateTray()
}

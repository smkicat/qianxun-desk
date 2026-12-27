//go:build windows || (darwin && !ios)

package main

import (
	"context"
	"github.com/egoist/mygo"
	"sync/atomic"
	"time"
)

var checking atomic.Bool

func startupUpdate(a *application) {
	if bad := mygo.Updater.RolledBack(); bad != "" {
		a.errorText.Set("更新未能正常启动，已恢复上一版本")
	}
	// The login form never waits for the feed or requires it to be published.
	go checkUpdate(a, false)
}

func checkUpdate(a *application, manual bool) {
	if !checking.CompareAndSwap(false, true) {
		return
	}
	defer checking.Store(false)
	show := func(text string) {
		if !manual {
			return
		}
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{Title: "千寻客服", Message: text, Buttons: []string{"关闭"}})
	}
	if !mygo.Updater.Enabled() {
		show("当前安装方式不支持内置更新，请使用已验证的安装包。")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	up, err := mygo.Updater.Check(ctx)
	cancel()
	if err != nil {
		show("暂时无法取得更新清单，当前版本可继续使用。")
		return
	}
	if up == nil {
		show("已是最新版本")
		return
	}
	if !manual {
		if a.view != nil {
			a.view.Post(func() {
				if d := a.login.Peek(); d != nil {
					d.tell("有新版本可用，请在设置中检查更新")
				} else {
					a.errorText.Set("有新版本可用，可在登录后进入设置更新")
				}
			})
		}
		return
	}
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{Title: "更新千寻客服", Message: "发现版本 " + up.Version, Detail: "安装前将校验签名。当前会话继续可用，下次启动生效。", Buttons: []string{"稍后", "下载并安装"}})
	if err != nil || answer.Button != 1 {
		return
	}
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	// MyGo validates update signatures against the public key compiled into
	// the installed app and rolls back a failed first launch.
	if err := up.Install(ctx, nil); err != nil {
		show("更新未能通过校验或安装失败，请继续使用当前版本。")
		return
	}
	show("更新已准备好。完成接待后请从托盘退出，再重新启动。")
}

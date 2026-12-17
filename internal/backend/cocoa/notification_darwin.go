//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var loadNotifications = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/UserNotifications.framework/UserNotifications", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	return err
})

// UNUserNotificationCenter requires a bundle identifier. For `go run` use
// macOS's display notification command, passing text as data, never source.
const displayNotification = `on run argv
	display notification (item 2 of argv) with title (item 1 of argv)
end run`

func Notify(ctx context.Context, appName, title, body string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if title == "" {
		title = appName
	}
	for _, s := range []string{title, body} {
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return errors.New("goicocoa: invalid notification text")
		}
	}
	if err := loadAppKit(); err != nil {
		return err
	}
	center, err := notificationCenter()
	if err != nil {
		return err
	}
	if center == 0 {
		out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-e", displayNotification, "--", title, body).CombinedOutput()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("goicocoa: notification: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	result := make(chan error, 1)
	auth := objc.NewBlock(func(_ objc.Block, granted bool, failure id) {
		switch {
		case failure != 0:
			result <- errors.New(text(msg(failure, "localizedDescription")))
		case !granted:
			result <- errors.New("goicocoa: notification permission denied")
		default:
			result <- nil
		}
	})
	msg(center, "requestAuthorizationWithOptions:completionHandler:", 4, auth) // alert
	auth.Release()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-result:
		if err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	postNotification(center, title, body, result)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-result:
		return err
	}
}

func notificationCenter() (id, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer pool()()
	if msg(msg(class("NSBundle"), "mainBundle"), "bundleIdentifier") == 0 {
		return 0, nil
	}
	if err := loadNotifications(); err != nil {
		return 0, err
	}
	return msg(class("UNUserNotificationCenter"), "currentNotificationCenter"), nil
}

func postNotification(center id, title, body string, result chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer pool()()
	content := msg(class("UNMutableNotificationContent"), "new")
	defer msg(content, "release")
	msg(content, "setTitle:", str(title))
	msg(content, "setBody:", str(body))
	identifier := msg(msg(class("NSUUID"), "UUID"), "UUIDString")
	request := msg(class("UNNotificationRequest"), "requestWithIdentifier:content:trigger:", identifier, content, 0)
	complete := objc.NewBlock(func(_ objc.Block, failure id) {
		if failure != 0 {
			result <- errors.New(text(msg(failure, "localizedDescription")))
		} else {
			result <- nil
		}
	})
	defer complete.Release()
	msg(center, "addNotificationRequest:withCompletionHandler:", request, complete)
}

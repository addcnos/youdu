package youdu_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	noticeTitle = "维护通知"
	smsFrom     = "+15550100000"
	mailbox     = "user@example.org"
)

func TestNoticeContent(t *testing.T) {
	t.Run("typed entry point", func(t *testing.T) {
		_, found := reflect.TypeFor[*youdu.Client]().MethodByName("SendSysMessage")
		assert.False(t, found, "legacy system messages bypass recipient validation")
	})
	t.Run("system", testSystemNotice)
	t.Run("SMS reply", testSMSReply)
	t.Run("mail", testMailNotice)
	t.Run("invalid input", testInvalidNotices)
	t.Run("business failure", testNoticeFailure)
}

func checkNotice(t *testing.T, to youdu.Recipient, body youdu.AppMessage, expected string) {
	t.Helper()
	var want map[string]any
	require.NoError(t, json.Unmarshal([]byte(expected), &want))
	var sends atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sends.Add(1)
		assert.True(t, r.URL.RawQuery == "accessToken=sample-1", "unexpected authentication")
		assert.Equal(t, "notice", r.Header.Get("X-Request-ID"))
		checkMessage(t, r, want)
		_, _ = io.WriteString(w, messageOK)
	}), youdu.WithTokenProvider(provider))
	require.NoError(t, client.Messages.Send(t.Context(), to, body, youdu.WithRequestHeader("X-Request-ID", "notice")))
	assert.EqualValues(t, 1, provider.lookups.Load())
	assert.EqualValues(t, 1, sends.Load())
}

func testSystemNotice(t *testing.T) {
	t.Run("snapshot of pointer parts", func(t *testing.T) {
		text, link := youdu.Text(greeting), youdu.Link("详情", portalURL).WithSSO()
		seconds := 5
		body := youdu.System(youdu.SystemNotice{
			Title: noticeTitle, PopDuration: &seconds, Parts: []youdu.SystemPart{&text, &link},
		})
		text.Content, link.URL, seconds = "其他通知", "https://other.example.org", 0
		checkNotice(t, youdu.ToUser(account), body, `{
			"toUser":"10001","msgType":"sysMsg",
			"sysMsg":{"title":"维护通知","popDuration":5,"msg":[
				{"text":{"content":"你好"}},
				{"link":{"title":"详情","url":"https://example.org/home?a=1&b=2","action":1}}
			]}
		}`)
	})
	t.Run("targeted parts", func(t *testing.T) {
		parts := []youdu.SystemPart{
			youdu.Text("今晚升级"),
			youdu.Link("详情", portalURL).WithSSO(),
			youdu.Text("谢谢"),
		}
		body := youdu.System(youdu.SystemNotice{Title: noticeTitle, PopDuration: new(6), Parts: parts})
		parts[0] = nil
		checkNotice(t, youdu.ToUser(account).WithDepartments(3, 7), &body, `{
			"toUser":"10001","toDept":"3|7","msgType":"sysMsg",
			"sysMsg":{"title":"维护通知","popDuration":6,"msg":[
				{"text":{"content":"今晚升级"}},
				{"link":{"title":"详情","url":"https://example.org/home?a=1&b=2","action":1}},
				{"text":{"content":"谢谢"}}
			]}
		}`)
	})
	t.Run("all including offline", func(t *testing.T) {
		body := youdu.System(youdu.SystemNotice{
			Title: noticeTitle, PopDuration: new(0), Parts: []youdu.SystemPart{youdu.Text(greeting)},
		})
		checkNotice(t, youdu.ToAll(), body, `{
			"toAll":{"onliyOnline":false},"msgType":"sysMsg",
			"sysMsg":{"title":"维护通知","popDuration":0,"msg":[{"text":{"content":"你好"}}]}
		}`)
	})
	t.Run("online only", func(t *testing.T) {
		link := youdu.Link("详情", portalURL)
		body := youdu.System(youdu.SystemNotice{
			Title: noticeTitle, OnlyOnline: true, Parts: []youdu.SystemPart{&link},
		})
		checkNotice(t, youdu.ToAll(), body, `{
			"toAll":{"onliyOnline":true},"msgType":"sysMsg",
			"sysMsg":{"title":"维护通知","msg":[
				{"link":{"title":"详情","url":"https://example.org/home?a=1&b=2","action":0}}
			]}
		}`)
	})
	t.Run("maximum title", func(t *testing.T) {
		title := strings.Repeat("测", 64)
		text := youdu.Text(greeting)
		body := youdu.System(youdu.SystemNotice{Title: title, PopDuration: new(-1), Parts: []youdu.SystemPart{&text}})
		checkNotice(t, youdu.ToDepartments(8), body, `{
			"toDept":"8","msgType":"sysMsg",
			"sysMsg":{"title":"`+title+`","popDuration":-1,"msg":[{"text":{"content":"你好"}}]}
		}`)
	})
}

func testSMSReply(t *testing.T) {
	sms := youdu.SMS(smsFrom, " 已收到 👋\n")
	checkNotice(t, youdu.ToUsers("a", "b").WithDepartments(2), sms, `{
		"toUser":"a|b","toDept":"2","msgType":"sms","sms":{"from":"+15550100000","content":" 已收到 👋\n"}
	}`)
	checkNotice(t, youdu.ToAll(), &sms, `{
		"toDept":"0","msgType":"sms","sms":{"from":"+15550100000","content":" 已收到 👋\n"}
	}`)
}

func testMailNotice(t *testing.T) {
	t.Run("new to mailboxes", func(t *testing.T) {
		body := youdu.Mail(youdu.MailNotice{
			Action: youdu.MailNew, Subject: "周报", FromEmail: "ops@example.org",
			SentAt: time.Unix(4294967297, 0), Link: portalURL,
		})
		checkNotice(t, youdu.ToEmails(mailbox, "b@example.org"), &body, `{
			"toEmail":"user@example.org|b@example.org","msgType":"mail",
			"mail":{"action":"new","subject":"周报","fromEmail":"ops@example.org",
				"time":4294967297,"link":"https://example.org/home?a=1&b=2"}
		}`)
	})
	t.Run("account takes priority", func(t *testing.T) {
		body := youdu.Mail(youdu.MailNotice{FromUser: "ops", FromEmail: "other@example.org"})
		checkNotice(t, youdu.ToUsers("a", "b"), body, `{
			"toUser":"a|b","msgType":"mail","mail":{"action":"new","fromUser":"ops"}
		}`)
	})
	t.Run("explicit Unix epoch", func(t *testing.T) {
		body := youdu.Mail(youdu.MailNotice{SentAt: time.Unix(0, 0)})
		checkNotice(t, youdu.ToUser(account), body, `{
			"toUser":"10001","msgType":"mail","mail":{"action":"new","time":0}
		}`)
	})
	t.Run("clear unread", func(t *testing.T) {
		body := youdu.Mail(youdu.MailNotice{Action: youdu.MailUnread, UnreadCount: 0})
		checkNotice(t, youdu.ToEmails(mailbox), body, `{
			"toEmail":"user@example.org","msgType":"mail","mail":{"action":"unread","unreadCount":0}
		}`)
	})
	t.Run("update unread", func(t *testing.T) {
		body := youdu.Mail(youdu.MailNotice{Action: youdu.MailUnread, UnreadCount: 5})
		checkNotice(t, youdu.ToUser(account), body, `{
			"toUser":"10001","msgType":"mail","mail":{"action":"unread","unreadCount":5}
		}`)
	})
	t.Run("maximum mailboxes", func(t *testing.T) {
		emails := make([]string, 1000)
		for i := range emails {
			emails[i] = fmt.Sprintf("user%d@example.org", i)
		}
		to := youdu.ToEmails(emails...)
		expected := strings.Join(emails, "|")
		emails[0] = ""
		checkNotice(t, to, youdu.Mail(youdu.MailNotice{Action: youdu.MailNew}), `{
			"toEmail":"`+expected+`","msgType":"mail","mail":{"action":"new"}
		}`)
	})
}

func testInvalidNotices(t *testing.T) {
	var requests atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = io.WriteString(w, messageOK)
	}), youdu.WithTokenProvider(provider))
	user, email := youdu.ToUser(account), youdu.ToEmails(mailbox)
	mail := youdu.Mail(youdu.MailNotice{Action: youdu.MailNew})
	parts := []youdu.SystemPart{youdu.Text(greeting)}
	system := func(items ...youdu.SystemPart) youdu.SystemContent {
		return youdu.System(youdu.SystemNotice{Title: noticeTitle, Parts: items})
	}
	emails := make([]string, 1001)
	for i := range emails {
		emails[i] = mailbox
	}
	for _, tc := range []struct {
		name string
		to   youdu.Recipient
		body youdu.AppMessage
	}{
		{"no title", user, youdu.System(youdu.SystemNotice{Parts: parts})},
		{"long title", user, youdu.System(youdu.SystemNotice{Title: strings.Repeat("测", 65), Parts: parts})},
		{"online targeted", user, youdu.System(youdu.SystemNotice{Title: noticeTitle, OnlyOnline: true, Parts: parts})},
		{"no parts", user, system()},
		{"nil part", user, system(youdu.Text(greeting), nil)},
		{"nil text", user, system((*youdu.TextContent)(nil))},
		{"nil link", user, system((*youdu.LinkContent)(nil))},
		{"blank text", user, system(youdu.Text(" \t"))},
		{"invalid link", user, system(youdu.Text(greeting), youdu.Link("详情", ""))},
		{"blank SMS source", user, youdu.SMS(" ", greeting)},
		{"empty SMS reply", user, youdu.SMS(smsFrom, "")},
		{"invalid SMS encoding", user, youdu.SMS(smsFrom, "\xff")},
		{"unknown action", user, youdu.Mail(youdu.MailNotice{Action: "other"})},
		{"negative unread", user, youdu.Mail(youdu.MailNotice{Action: youdu.MailUnread, UnreadCount: -1})},
		{"new with count", user, youdu.Mail(youdu.MailNotice{Action: youdu.MailNew, UnreadCount: 3})},
		{"missing unread action", user, youdu.Mail(youdu.MailNotice{UnreadCount: 1})},
		{"unread with subject", user, youdu.Mail(youdu.MailNotice{Action: youdu.MailUnread, Subject: "周报"})},
		{"unread with sender", user, youdu.Mail(youdu.MailNotice{Action: youdu.MailUnread, FromUser: account})},
		{"unread with link", user, youdu.Mail(youdu.MailNotice{Action: youdu.MailUnread, Link: portalURL})},
		{"bad subject", user, youdu.Mail(youdu.MailNotice{Subject: "\xff"})},
		{"bad link", user, youdu.Mail(youdu.MailNotice{Link: "\xff"})},
		{"bad sender", user, youdu.Mail(youdu.MailNotice{FromUser: " "})},
		{"bad sender email", user, youdu.Mail(youdu.MailNotice{FromEmail: "a|b"})},
		{"mail to department", youdu.ToDepartments(1), mail},
		{"mail to mixed departments", user.WithDepartments(1), mail},
		{"mail to all", youdu.ToAll(), mail},
		{"mailbox and department", email.WithDepartments(2), mail},
		{"no mailboxes", youdu.ToEmails(), mail},
		{"blank mailbox", youdu.ToEmails(mailbox, " "), mail},
		{"joined mailboxes", youdu.ToEmails("a@example.org|b@example.org"), mail},
		{"invalid mailbox encoding", youdu.ToEmails("\xff"), mail},
		{"too many mailboxes", youdu.ToEmails(emails...), mail},
		{"text to mailbox", email, youdu.Text(greeting)},
		{"image to mailbox", email, youdu.Image("image")},
		{"system to mailbox", email, system(parts...)},
		{"SMS to mailbox", email, youdu.SMS(smsFrom, greeting)},
		{"nil system", user, (*youdu.SystemContent)(nil)},
		{"nil SMS", user, (*youdu.SMSContent)(nil)},
		{"nil mail", user, (*youdu.MailContent)(nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Error(t, client.Messages.Send(t.Context(), tc.to, tc.body))
			assert.Zero(t, provider.lookups.Load())
			assert.Zero(t, requests.Load())
		})
	}
}

func testNoticeFailure(t *testing.T) {
	var sends atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sends.Add(1)
		_, _ = io.WriteString(w, `{"errcode":100002,"errmsg":"expired"}`)
	}), youdu.WithTokenProvider(provider), youdu.WithRetryPolicy(func(string, int, int, error) bool { return true }))
	body := youdu.Mail(youdu.MailNotice{Action: youdu.MailUnread})
	err := client.Messages.Send(t.Context(), youdu.ToEmails(mailbox), body)
	var apiErr *youdu.Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 100002, apiErr.Code)
	assert.EqualValues(t, 1, provider.invalidations.Load())
	assert.EqualValues(t, 1, sends.Load())
}

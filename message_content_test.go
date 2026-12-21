package youdu_test

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

const (
	portalURL = "https://example.org/home?a=1&b=2"
	coverID   = "cover"
)

func TestAppContent(t *testing.T) {
	t.Run("typed entry point", func(t *testing.T) {
		for _, name := range []string{
			"SendImageMessage", "SendFileMessage", "SendLinkMessage", "SendMpNewsMessage", "SendExLinkMessage",
		} {
			_, found := reflect.TypeFor[*youdu.Client]().MethodByName(name)
			assert.False(t, found, "legacy %s bypasses recipient validation", name)
		}
	})
	articles := []youdu.Article{
		{Title: "第一条", CoverMediaID: "a", Content: "正文 👋\n", Digest: "摘要", ShowCover: true},
		{Title: "二", CoverMediaID: "b", Content: "2"},
		{Title: "三", CoverMediaID: "c", Content: "3"},
		{Title: "四", CoverMediaID: "d", Content: "4"},
		{Title: "五", CoverMediaID: "e", Content: "5"},
	}
	links := []youdu.ExternalLink{
		{Title: "甲", URL: portalURL, CoverMediaID: coverID, Digest: "详情"},
		{Title: "乙", URL: "https://example.org/2", CoverMediaID: "b"},
		{Title: "丙", URL: "https://example.org/3", CoverMediaID: "c"},
		{Title: "丁", URL: "https://example.org/4", CoverMediaID: "d"},
		{Title: "戊", URL: "https://example.org/5", CoverMediaID: "e"},
	}
	news, external := youdu.News(articles...), youdu.ExternalLinks(links...)
	articles[0], links[0] = youdu.Article{}, youdu.ExternalLink{}
	direct := youdu.Link("门户", portalURL)
	sso := direct.WithSSO()
	for _, tc := range []struct {
		name string
		kind string
		body youdu.AppMessage
		want string
	}{
		{"image", "image", youdu.Image("img"), `{"media_id":"img"}`},
		{"file", "file", youdu.File("doc"), `{"media_id":"doc"}`},
		{"direct link", "link", direct, `{"title":"门户","url":"https://example.org/home?a=1&b=2","action":0}`},
		{"SSO link", "link", &sso, `{"title":"门户","url":"https://example.org/home?a=1&b=2","action":1}`},
		{"news", "mpnews", news, `[
			{"title":"第一条","media_id":"a","content":"正文 👋\n","digest":"摘要","showFront":1},
			{"title":"二","media_id":"b","content":"2","showFront":0},
			{"title":"三","media_id":"c","content":"3","showFront":0},
			{"title":"四","media_id":"d","content":"4","showFront":0},
			{"title":"五","media_id":"e","content":"5","showFront":0}
		]`},
		{"external links", "exlink", external, `[
			{"title":"甲","url":"https://example.org/home?a=1&b=2","digest":"详情","media_id":"cover"},
			{"title":"乙","url":"https://example.org/2","media_id":"b"},
			{"title":"丙","url":"https://example.org/3","media_id":"c"},
			{"title":"丁","url":"https://example.org/4","media_id":"d"},
			{"title":"戊","url":"https://example.org/5","media_id":"e"}
		]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var content any
			require.NoError(t, json.Unmarshal([]byte(tc.want), &content))
			var sends atomic.Int32
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sends.Add(1)
				assert.True(t, r.URL.RawQuery == "accessToken=sample-1", "unexpected authentication")
				assert.Equal(t, "once", r.Header.Get("X-Request-ID"))
				checkMessage(t, r, map[string]any{"toDept": "7|9", msgTypeField: tc.kind, tc.kind: content})
				_, _ = io.WriteString(w, messageOK)
			}), youdu.WithTokenProvider(&messageProvider{}))
			err := client.Messages.Send(t.Context(), youdu.ToDepartments(7, 9), tc.body,
				youdu.WithRequestHeader("X-Request-ID", "once"))
			require.NoError(t, err)
			assert.EqualValues(t, 1, sends.Load())
		})
	}
	t.Run("validation", testInvalidAppContent)
	t.Run("rejected token", testAppContentFailure)
}

func testInvalidAppContent(t *testing.T) {
	var sends atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sends.Add(1)
		_, _ = io.WriteString(w, messageOK)
	}), youdu.WithTokenProvider(provider))
	article := youdu.Article{Title: "通知", CoverMediaID: coverID, Content: greeting}
	link := youdu.ExternalLink{Title: "门户", URL: portalURL, CoverMediaID: coverID}
	longTitle := strings.Repeat("标", 65)
	for _, tc := range []struct {
		name string
		body youdu.AppMessage
	}{
		{"blank image", youdu.Image(" \t")},
		{"empty file", youdu.File("")},
		{"invalid media ID", youdu.File("\xff")},
		{"missing link title", youdu.Link("", portalURL)},
		{"long link title", youdu.Link(longTitle, portalURL)},
		{"blank URL", youdu.Link(greeting, "  ").WithSSO()},
		{"empty news", youdu.News()},
		{"six articles", youdu.News(article, article, article, article, article, article)},
		{"missing article title", youdu.News(youdu.Article{CoverMediaID: coverID, Content: greeting})},
		{"missing article cover", youdu.News(article, youdu.Article{Title: greeting, Content: greeting})},
		{"missing article content", youdu.News(youdu.Article{Title: greeting, CoverMediaID: coverID})},
		{"invalid digest", youdu.News(youdu.Article{
			Title: greeting, CoverMediaID: coverID, Content: greeting, Digest: "\xff",
		})},
		{"empty links", youdu.ExternalLinks()},
		{"six links", youdu.ExternalLinks(link, link, link, link, link, link)},
		{"missing link cover", youdu.ExternalLinks(link, youdu.ExternalLink{Title: greeting, URL: portalURL})},
		{"missing link URL", youdu.ExternalLinks(youdu.ExternalLink{Title: greeting, CoverMediaID: coverID})},
		{"long external title", youdu.ExternalLinks(youdu.ExternalLink{
			Title: longTitle, URL: portalURL, CoverMediaID: coverID,
		})},
		{"nil image", (*youdu.ImageContent)(nil)},
		{"nil file", (*youdu.FileContent)(nil)},
		{"nil link", (*youdu.LinkContent)(nil)},
		{"nil news", (*youdu.NewsContent)(nil)},
		{"nil external links", (*youdu.ExternalLinksContent)(nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Error(t, client.Messages.Send(t.Context(), youdu.ToUser(account), tc.body))
			assert.Zero(t, provider.lookups.Load())
			assert.Zero(t, sends.Load())
		})
	}
}

func testAppContentFailure(t *testing.T) {
	var sends atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sends.Add(1)
		_, _ = io.WriteString(w, `{"errcode":100002,"errmsg":"expired"}`)
	}), youdu.WithTokenProvider(provider))
	err := client.Messages.Send(t.Context(), youdu.ToUser(account), youdu.Image("img"))
	var apiErr *youdu.Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 100002, apiErr.Code)
	assert.EqualValues(t, 1, provider.invalidations.Load())
	assert.EqualValues(t, 1, sends.Load())
}

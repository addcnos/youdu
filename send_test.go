package youdu_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
)

func TestSendUpload(t *testing.T) {
	data := []byte(greeting)
	path := filepath.Join(t.TempDir(), mediaName)
	local := youdu.FromFile(path)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	src := &mediaReader{Reader: iotest.OneByteReader(bytes.NewReader(data))}
	inMemory := youdu.FromBytes(mediaName, data)
	for _, tc := range []struct {
		name string
		body youdu.SendContent
		kind youdu.FileType
	}{
		{"image from disk", local.AsImage(), youdu.FileTypeImage},
		{"same path as file", local.AsFile(), youdu.FileTypeFile},
		{"image from bytes", inMemory.AsImage(), youdu.FileTypeImage},
		{"reuse bytes as file", inMemory.AsFile(), youdu.FileTypeFile},
		{"stream", youdu.FromReader(mediaName, src).AsImage(), youdu.FileTypeImage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			reply := sessionResult(t, mediaResult)
			kind := string(tc.kind)
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "send-1", r.Header.Get("X-Request-ID"))
				switch calls.Add(1) {
				case 1:
					assert.Equal(t, mediaUploadPath, r.URL.Path)
					checkMediaParts(t, r, kind, data)
					_, _ = io.WriteString(w, reply)
				case 2:
					checkMessage(t, r, map[string]any{
						"toUser": account, msgTypeField: kind, kind: map[string]string{"media_id": mediaID},
					})
					_, _ = io.WriteString(w, messageOK)
				default:
					t.Errorf("unexpected request to %s", r.URL.Path)
				}
			}), youdu.WithTokenProvider(&messageProvider{}))
			result, err := youdu.Send(t.Context(), client, youdu.ToUser(account), tc.body,
				youdu.WithRequestHeader("X-Request-ID", "send-1"))
			require.NoError(t, err)
			assert.Equal(t, youdu.SendResult{MediaType: tc.kind, MediaID: mediaID}, result)
			assert.EqualValues(t, 2, calls.Load())
		})
	}
	assert.False(t, src.closed)
}

type sendMessages struct {
	youdu.MessageService
	bodies []youdu.AppMessage
	err    error
}

func (s *sendMessages) Send(
	_ context.Context, _ youdu.Recipient, body youdu.AppMessage, _ ...youdu.RequestOption,
) error {
	s.bodies = append(s.bodies, body)
	return s.err
}

type sendMedia struct {
	youdu.MediaService
	uploads []youdu.UploadMediaRequest
	info    *youdu.MediaInfo
	err     error
	cancel  context.CancelFunc
}

func (s *sendMedia) Upload(
	_ context.Context, req youdu.UploadMediaRequest, _ ...youdu.RequestOption,
) (*youdu.MediaInfo, error) {
	s.uploads = append(s.uploads, req)
	if s.cancel != nil {
		s.cancel()
	}
	return s.info, s.err
}

func TestSendExistingMessage(t *testing.T) {
	image, file := youdu.Image(mediaID), youdu.File(mediaID)
	for _, tc := range []struct {
		body youdu.AppMessage
		want youdu.SendResult
	}{
		{youdu.Text(greeting), youdu.SendResult{}},
		{youdu.Link(greeting, portalURL), youdu.SendResult{}},
		{image, youdu.SendResult{MediaType: youdu.FileTypeImage, MediaID: mediaID}},
		{&image, youdu.SendResult{MediaType: youdu.FileTypeImage, MediaID: mediaID}},
		{file, youdu.SendResult{MediaType: youdu.FileTypeFile, MediaID: mediaID}},
		{&file, youdu.SendResult{MediaType: youdu.FileTypeFile, MediaID: mediaID}},
	} {
		messages := &sendMessages{}
		client := &youdu.Client{Messages: messages}
		result, err := youdu.Send(t.Context(), client, youdu.ToUser(account), tc.body)
		require.NoError(t, err)
		assert.Equal(t, tc.want, result)
		assert.Equal(t, []youdu.AppMessage{tc.body}, messages.bodies)
	}
}

func TestSendPartialResult(t *testing.T) {
	path := filepath.Join(t.TempDir(), mediaName)
	require.NoError(t, os.WriteFile(path, []byte(greeting), 0o600))
	to := youdu.ToUser(account)
	media := &sendMedia{info: &youdu.MediaInfo{ID: mediaID}}
	messages := &sendMessages{err: context.DeadlineExceeded}
	client := &youdu.Client{Media: media, Messages: messages}
	result, err := youdu.Send(t.Context(), client, to, youdu.FromFile(path).AsImage())
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, youdu.SendResult{MediaType: youdu.FileTypeImage, MediaID: mediaID}, result)
	assert.Equal(t, []youdu.AppMessage{youdu.Image(mediaID)}, messages.bodies)
	require.Len(t, media.uploads, 1)
	file := media.uploads[0].File
	assert.Equal(t, mediaName, file.Name)
	_, err = file.Reader.Read(make([]byte, 1))
	require.ErrorIs(t, err, os.ErrClosed)

	// A separate, caller-initiated send can reuse the ID without another upload.
	messages.err = nil
	reused, err := youdu.Send(t.Context(), client, youdu.ToUser("10002"), youdu.Image(result.MediaID))
	require.NoError(t, err)
	assert.Equal(t, result, reused)
	assert.Len(t, messages.bodies, 2)
	assert.Len(t, media.uploads, 1)
}

func TestSendUploadStopsBeforeSend(t *testing.T) {
	fail := errors.New("upload failed")
	want := youdu.SendResult{MediaType: youdu.FileTypeFile, MediaID: mediaID}
	for _, tc := range []struct {
		name  string
		media *sendMedia
		want  youdu.SendResult
		err   error
	}{
		{"failed", &sendMedia{err: fail}, youdu.SendResult{}, fail},
		{"missing result", &sendMedia{}, youdu.SendResult{}, nil},
		{"invalid ID", &sendMedia{info: &youdu.MediaInfo{ID: " "}}, youdu.SendResult{}, nil},
		{"canceled after upload", &sendMedia{info: &youdu.MediaInfo{ID: mediaID}}, want, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.err == context.Canceled {
				tc.media.cancel = cancel
			}
			messages := &sendMessages{}
			client := &youdu.Client{Media: tc.media, Messages: messages}
			body := youdu.FromReader(mediaName, strings.NewReader(greeting)).AsFile()
			result, err := youdu.Send(ctx, client, youdu.ToUser(account), body)
			require.Error(t, err)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
			}
			assert.Equal(t, tc.want, result)
			assert.Len(t, tc.media.uploads, 1)
			assert.Empty(t, messages.bodies)
		})
	}
}

func TestSendPreflight(t *testing.T) {
	media, messages := &sendMedia{}, &sendMessages{}
	client := &youdu.Client{Media: media, Messages: messages}
	valid := youdu.ToUser(account)
	body := youdu.FromReader(mediaName, strings.NewReader(greeting)).AsImage()
	_, ready := body.(youdu.AppMessage)
	assert.False(t, ready, "pending uploads must not be accepted by MessageService.Send")
	for _, to := range []youdu.Recipient{
		{}, youdu.ToUser(" "), youdu.ToDepartments(0), youdu.ToEmails("alice@example.org"),
	} {
		result, err := youdu.Send(t.Context(), client, to, body)
		require.Error(t, err)
		assert.Zero(t, result)
	}
	_, err := youdu.Send(t.Context(), client, valid, body, youdu.WithRequestHeader("bad name", "value"))
	require.Error(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = youdu.Send(ctx, client, valid, body)
	require.ErrorIs(t, err, context.Canceled)
	for _, c := range []*youdu.Client{nil, {Media: media}, {Messages: messages}} {
		_, err = youdu.Send(t.Context(), c, valid, body)
		require.Error(t, err)
	}
	assert.Empty(t, media.uploads)
	assert.Empty(t, messages.bodies)
}

func TestSendLocalErrors(t *testing.T) {
	var calls atomic.Int32
	provider := &messageProvider{}
	client := newMessageClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	}), youdu.WithTokenProvider(provider), youdu.WithFileLimit(mediaLimit))
	dir := t.TempDir()
	src := &mediaReader{Reader: iotest.ErrReader(io.ErrUnexpectedEOF)}
	for _, tc := range []struct {
		name  string
		body  youdu.SendContent
		cause error
	}{
		{"nil", nil, nil},
		{"typed nil image content", (*youdu.ImageContent)(nil), nil},
		{"blank ID", youdu.File(" "), nil},
		{"empty source", youdu.MediaSource{}.AsFile(), nil},
		{"missing path", youdu.FromFile(filepath.Join(dir, mediaName)).AsFile(), os.ErrNotExist},
		{"directory", youdu.FromFile(dir).AsImage(), nil},
		{"invalid name", youdu.FromBytes("", nil).AsImage(), nil},
		{"nil reader", youdu.FromReader(mediaName, (*bytes.Reader)(nil)).AsFile(), nil},
		{"read error", youdu.FromReader(mediaName, src).AsImage(), io.ErrUnexpectedEOF},
		{"over limit", youdu.FromBytes(mediaName, make([]byte, mediaLimit+1)).AsFile(), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := youdu.Send(t.Context(), client, youdu.ToUser(account), tc.body)
			require.Error(t, err)
			if tc.cause != nil {
				require.ErrorIs(t, err, tc.cause)
			}
			assert.Zero(t, result)
		})
	}
	assert.False(t, src.closed)
	assert.Zero(t, provider.lookups.Load())
	assert.Zero(t, calls.Load())
}

func TestSendNoReplay(t *testing.T) {
	for _, stage := range []string{mediaUploadPath, messagePath} {
		t.Run(stage, func(t *testing.T) {
			var uploads, sends atomic.Int32
			reply := sessionResult(t, mediaResult)
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case mediaUploadPath:
					uploads.Add(1)
					if stage == messagePath {
						_, _ = io.WriteString(w, reply)
						return
					}
				case messagePath:
					sends.Add(1)
				default:
					t.Errorf("unexpected request to %s", r.URL.Path)
				}
				_, _ = io.WriteString(w, mediaTokenError)
			}), youdu.WithTokenProvider(&messageProvider{}))

			body := youdu.FromBytes(mediaName, []byte(greeting)).AsFile()
			result, err := youdu.Send(t.Context(), client, youdu.ToUser(account), body)
			var apiErr *youdu.Error
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, 100002, apiErr.Code)
			assert.EqualValues(t, 1, uploads.Load())
			if stage == mediaUploadPath {
				assert.Zero(t, result)
				assert.Zero(t, sends.Load())
			} else {
				assert.Equal(t, youdu.SendResult{MediaType: youdu.FileTypeFile, MediaID: mediaID}, result)
				assert.EqualValues(t, 1, sends.Load())
			}
		})
	}
}

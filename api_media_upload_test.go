package youdu_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3"
	"github.com/addcnos/youdu/v3/internal/crypto"
)

const (
	mediaFileField  = "file"
	mediaImageKind  = "image"
	mediaLimit      = 32
	mediaName       = "a.png"
	mediaID         = "media-1"
	mediaUploadPath = "/proxy/cgi/media/upload"
	mediaSearchPath = "/proxy/cgi/media/search"
	mediaResult     = `{"mediaId":"media-1"}`
	mediaTokenError = `{"errcode":100002,"errmsg":"expired sample-1"}`
)

func TestMediaUpload(t *testing.T) {
	t.Run("typed entry points", func(t *testing.T) {
		for _, method := range []string{"UploadMedia", "SearchMedia"} {
			_, found := reflect.TypeFor[*youdu.Client]().MethodByName(method)
			assert.False(t, found, "legacy %s bypasses file validation", method)
		}
	})
	t.Run("multipart", testMediaMultipart)
	t.Run("streamed multipart", testStreamedMultipart)
	t.Run("upload then send", testUploadSessionFile)
	t.Run("size override", testUploadSizeOverride)
	t.Run("limits", testMediaLimits)
	t.Run("validation", testMediaValidation)
	t.Run("no replay", testMediaUploadFailures)
	t.Run("info", testMediaInfo)
	t.Run("invalid result", testMediaInvalidResult)
}

type mediaReader struct {
	io.Reader
	closed bool
}

func (r *mediaReader) Close() error {
	r.closed = true
	return nil
}

func uploadImage(src io.Reader, size int64) youdu.UploadMediaRequest {
	return youdu.UploadMediaRequest{
		Type: youdu.FileTypeImage,
		File: youdu.UploadFile{Name: mediaName, Reader: src, Size: size},
	}
}

func checkMediaToken(t *testing.T, r *http.Request, attempt int32) {
	t.Helper()
	assert.True(t, r.URL.RawQuery == fmt.Sprintf("accessToken=sample-%d", attempt), "unexpected media authentication")
}

func testMediaMultipart(t *testing.T) {
	data := bytes.Repeat([]byte{0, 255, '\n', 1}, 8)
	for _, tc := range []struct {
		build func(string, io.Reader) youdu.UploadMediaRequest
		want  string
	}{
		{youdu.ImageUpload, mediaImageKind},
		{youdu.FileUpload, mediaFileField},
		{youdu.VoiceUpload, "voice"},
		{youdu.VideoUpload, "video"},
	} {
		for _, size := range []int64{mediaLimit, -1} {
			t.Run(fmt.Sprintf("%s/%d", tc.want, size), func(t *testing.T) {
				var uploads atomic.Int32
				reply := sessionResult(t, mediaResult)
				client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					uploads.Add(1)
					assert.Equal(t, http.MethodPost, r.Method)
					assert.Equal(t, mediaUploadPath, r.URL.Path)
					checkMediaToken(t, r, 1)
					assert.Equal(t, "upload-1", r.Header.Get("X-Request-ID"))
					checkMediaParts(t, r, tc.want, data)
					_, _ = io.WriteString(w, reply)
				}), youdu.WithTokenProvider(&messageProvider{}), youdu.WithFileLimit(mediaLimit))
				src := &mediaReader{Reader: iotest.DataErrReader(bytes.NewReader(data))}
				req := tc.build(mediaName, src)
				if size >= 0 {
					req = req.WithSize(size)
				}
				assert.Equal(t, size, req.File.Size)
				result, err := client.Media.Upload(t.Context(), req, youdu.WithRequestHeader("X-Request-ID", "upload-1"))
				require.NoError(t, err)
				require.NotNil(t, result)
				assert.Equal(t, &youdu.MediaInfo{ID: mediaID, Name: mediaName, Size: int64(len(data))}, result)
				assert.False(t, src.closed)
				assert.EqualValues(t, 1, uploads.Load())
			})
		}
	}
}

func testStreamedMultipart(t *testing.T) {
	const chunk = 32 << 10
	for _, n := range []int{chunk - 1, chunk, chunk + 1, 4*chunk + 17} {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(i ^ (i >> 8))
		}
		for _, size := range []int64{-1, int64(n)} {
			t.Run(fmt.Sprintf("%d/%d", n, size), func(t *testing.T) {
				reply := sessionResult(t, mediaResult)
				client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					assert.Empty(t, r.TransferEncoding)
					assert.Positive(t, r.ContentLength)
					checkMediaParts(t, r, mediaFileField, data)
					_, _ = io.WriteString(w, reply)
				}), youdu.WithTokenProvider(&messageProvider{}), youdu.WithFileLimit(int64(n)))
				src := &mediaReader{Reader: iotest.HalfReader(bytes.NewReader(data))}
				req := youdu.FileUpload(mediaName, src).WithSize(size)
				info, err := client.Media.Upload(t.Context(), req, youdu.RequestOptionFunc(func(r *http.Request) error {
					assert.Nil(t, r.GetBody)
					return nil
				}))
				require.NoError(t, err)
				assert.Equal(t, &youdu.MediaInfo{ID: mediaID, Name: mediaName, Size: int64(n)}, info)
				assert.False(t, src.closed)
			})
		}
	}
}

func testUploadSessionFile(t *testing.T) {
	for _, content := range []string{"", "会议记录"} {
		t.Run(fmt.Sprintf("%d bytes", len(content)), func(t *testing.T) {
			var calls atomic.Int32
			reply := sessionResult(t, mediaResult)
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch calls.Add(1) {
				case 1:
					assert.Equal(t, mediaUploadPath, r.URL.Path)
					checkMediaParts(t, r, mediaFileField, []byte(content))
					_, _ = io.WriteString(w, reply)
				case 2:
					assert.Equal(t, sessionSendPath, r.URL.Path)
					checkEncryptedPost(t, r, map[string]any{
						"sender": sessionSender, "receiver": account, msgTypeField: mediaFileField,
						mediaFileField: map[string]any{"media_id": mediaID, "name": mediaName, "size": len(content)},
					})
					_, _ = io.WriteString(w, messageOK)
				default:
					t.Errorf("unexpected extra request to %s", r.URL.Path)
				}
			}), youdu.WithTokenProvider(&messageProvider{}))
			media, err := client.Media.Upload(t.Context(), youdu.FileUpload(mediaName, strings.NewReader(content)))
			require.NoError(t, err)
			require.NotNil(t, media)
			err = client.Sessions.Send(t.Context(), sessionSender, youdu.Direct(account), media.SessionFile())
			require.NoError(t, err)
			assert.EqualValues(t, 2, calls.Load())
		})
	}
}

func testUploadSizeOverride(t *testing.T) {
	src := strings.NewReader("data")
	original := youdu.FileUpload("report.pdf", src)
	sized := original.WithSize(4)
	empty := sized.WithSize(0)

	assert.Equal(t, int64(-1), original.File.Size)
	assert.Equal(t, int64(4), sized.File.Size)
	assert.Zero(t, empty.File.Size)
	assert.Equal(t, youdu.FileTypeFile, sized.Type)
	assert.Equal(t, "report.pdf", sized.File.Name)
	assert.Same(t, src, sized.File.Reader)
	assert.Equal(t, 4, src.Len())
	checkUploadRejected(t, t.Context(), empty, nil)
}

func checkMediaParts(t *testing.T, r *http.Request, kind string, data []byte) {
	t.Helper()
	if !assert.NoError(t, r.ParseMultipartForm(4096)) || !assert.NotNil(t, r.MultipartForm) {
		return
	}
	fields, files := r.MultipartForm.Value, r.MultipartForm.File
	assert.Len(t, fields, 3)
	assert.Equal(t, []string{"123"}, fields["buin"])
	assert.Equal(t, []string{messageApp}, fields["appId"])
	assert.Len(t, files, 1)
	if !assert.Len(t, fields["encrypt"], 1) || !assert.Len(t, files[mediaFileField], 1) {
		return
	}
	codec, err := crypto.New(messageKey(), messageApp)
	if !assert.NoError(t, err) {
		return
	}
	meta, err := codec.Decrypt(fields["encrypt"][0])
	if !assert.NoError(t, err) {
		return
	}
	var got map[string]string
	assert.NoError(t, json.Unmarshal(meta, &got))
	assert.True(t, len(got) == 2 && got["type"] == kind && got["name"] == mediaName, "invalid encrypted metadata")
	part := files[mediaFileField][0]
	assert.True(t, part.Filename == mediaFileField, "unexpected multipart filename")
	f, err := part.Open()
	if !assert.NoError(t, err) {
		return
	}
	encoded, err := io.ReadAll(f)
	assert.NoError(t, f.Close())
	assert.NoError(t, err)
	plain, err := codec.Decrypt(string(encoded))
	assert.NoError(t, err)
	assert.True(t, bytes.Equal(plain, data), "unexpected file contents")
}

func testMediaLimits(t *testing.T) {
	for _, limit := range []int64{-1, 0, math.MaxInt64} {
		_, err := youdu.NewClient("https://example.org", 123, messageApp, messageKey(), youdu.WithFileLimit(limit))
		require.Error(t, err)
	}
	for _, tc := range []struct {
		name         string
		size         int64
		actual, read int
	}{
		{"known over limit", 33, 33, 0},
		{"unknown over limit", -1, 33, 33},
		{"bounded stream", -1, 1024, 33},
		{"too short", 32, 31, 31},
		{"too long", 1, 1024, 2},
		{"empty declared", 0, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := bytes.NewReader(make([]byte, tc.actual))
			checkUploadRejected(t, t.Context(), uploadImage(src, tc.size), nil)
			assert.Equal(t, tc.read, tc.actual-src.Len())
		})
	}
	for _, size := range []int64{32, -1} {
		t.Run(fmt.Sprintf("reader error/%d", size), func(t *testing.T) {
			failure := errors.New("read interrupted")
			src := &mediaReader{Reader: io.MultiReader(strings.NewReader("data"), iotest.ErrReader(failure))}
			checkUploadRejected(t, t.Context(), uploadImage(src, size), failure)
			assert.False(t, src.closed)
		})
	}
}

func checkUploadRejected(t *testing.T, ctx context.Context, req youdu.UploadMediaRequest, cause error) {
	t.Helper()
	provider := &messageProvider{}
	var sent atomic.Int32
	client := newMessageClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { sent.Add(1) }),
		youdu.WithTokenProvider(provider), youdu.WithFileLimit(mediaLimit))
	result, err := client.Media.Upload(ctx, req)
	require.Error(t, err)
	if cause != nil {
		assert.ErrorIs(t, err, cause)
	}
	assert.Nil(t, result)
	assert.Zero(t, provider.lookups.Load())
	assert.Zero(t, sent.Load())
}

func testMediaValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*youdu.UploadMediaRequest)
	}{
		{"unsupported type", func(r *youdu.UploadMediaRequest) { r.Type = "audio" }},
		{"empty name", func(r *youdu.UploadMediaRequest) { r.File.Name = " " }},
		{"bad encoding", func(r *youdu.UploadMediaRequest) { r.File.Name = "\xff" }},
		{"nil reader", func(r *youdu.UploadMediaRequest) { r.File.Reader = nil }},
		{"typed nil reader", func(r *youdu.UploadMediaRequest) { r.File.Reader = (*bytes.Reader)(nil) }},
		{"negative length", func(r *youdu.UploadMediaRequest) { r.File.Size = -2 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.NewReader("data")
			req := uploadImage(src, -1)
			tc.change(&req)
			checkUploadRejected(t, t.Context(), req, nil)
			assert.Equal(t, 4, src.Len())
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	src := strings.NewReader("data")
	checkUploadRejected(t, ctx, uploadImage(src, -1), context.Canceled)
	assert.Equal(t, 4, src.Len())
}

func testMediaUploadFailures(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable, 0} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var sent atomic.Int32
			provider := &messageProvider{}
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sent.Add(1)
				_, _ = io.Copy(io.Discard, r.Body)
				if status == 0 {
					panic(http.ErrAbortHandler)
				}
				w.WriteHeader(status)
				_, _ = io.WriteString(w, mediaTokenError)
			}), youdu.WithTokenProvider(provider), youdu.WithRetryPolicy(func(string, int, int, error) bool { return true }))
			result, err := client.Media.Upload(t.Context(), uploadImage(strings.NewReader(""), 0))
			require.Error(t, err)
			assert.Nil(t, result)
			assert.EqualValues(t, 1, sent.Load())
			assert.EqualValues(t, 1, provider.lookups.Load())
			if status != 0 {
				var apiErr *youdu.Error
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, status, apiErr.HTTPStatus)
				if status == http.StatusOK {
					assert.Equal(t, 100002, apiErr.Code)
					assert.EqualValues(t, 1, provider.invalidations.Load())
					assert.False(t, strings.Contains(err.Error(), "sample-1"))
				}
			}
		})
	}
}

func testMediaInfo(t *testing.T) {
	var count atomic.Int32
	reply := sessionResult(t, `{"name":"文件.pdf","size":9007199254740993}`)
	client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := count.Add(1)
		assert.Equal(t, mediaSearchPath, r.URL.Path)
		assert.Equal(t, "media-agent", r.UserAgent())
		checkMediaToken(t, r, n)
		checkEncryptedPost(t, r, map[string]any{"mediaId": mediaID})
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, reply)
	}), youdu.WithTokenProvider(&messageProvider{}), youdu.WithFileLimit(mediaLimit))
	for _, invalid := range []string{" ", "\xff"} {
		result, err := client.Media.Info(t.Context(), invalid)
		require.Error(t, err)
		assert.Nil(t, result)
	}
	assert.Zero(t, count.Load())
	info, err := client.Media.Info(t.Context(), mediaID, youdu.WithUserAgent("media-agent"))
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.Equal(t, mediaID, info.ID)
	assert.True(t, info.Name == "文件.pdf")
	assert.Equal(t, int64(9007199254740993), info.Size)
	assert.EqualValues(t, 2, count.Load())
}

func testMediaInvalidResult(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		upload     bool
	}{
		{"missing ID", `{}`, true},
		{"blank ID", `{"mediaId":" "}`, true},
		{"duplicate ID", `{"mediaId":"one","mediaId":"two"}`, true},
		{"blank name", `{"name":" ","size":0}`, false},
		{"missing size", `{"name":"file"}`, false},
		{"null size", `{"name":"file","size":null}`, false},
		{"negative size", `{"name":"file","size":-1}`, false},
		{"conflicting size", `{"name":"file","size":0,"Size":1}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply := sessionResult(t, tc.body)
			client := newMessageClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, reply)
			}), youdu.WithTokenProvider(&messageProvider{}))
			if tc.upload {
				out, err := client.Media.Upload(t.Context(), uploadImage(strings.NewReader("x"), 1))
				require.Error(t, err)
				assert.Nil(t, out)
			} else {
				out, err := client.Media.Info(t.Context(), mediaID)
				require.Error(t, err)
				assert.Nil(t, out)
			}
		})
	}
}

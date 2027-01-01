package youdu

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// MenuService retrieves conversation exports through [Client.Menus].
// See https://youdu.cn/doc#41-145.
type MenuService interface {
	// Download writes the decrypted ZIP for a custom menu redirect's file_id.
	// Verify the redirect token with [SSOService.Identify] and authorize the
	// user before calling Download. The SDK obtains its own application token.
	//
	// The SDK checks [WithFileLimit] and the ZIP directory before writing.
	// ZIPs of 32 KiB or more require encrypted temporary storage. The SDK
	// may retry once before writing starts. The caller owns dst. A write failure can
	// leave partial output and is never retried. Use [ReadArchive] to validate
	// and read the entries with a separate limit on expanded bytes.
	Download(ctx context.Context, fileID string, dst io.Writer, opts ...RequestOption) error
}

type menuService struct{ client *Client }

func (s *menuService) Download(ctx context.Context, fileID string, dst io.Writer, opts ...RequestOption) error {
	if !validMessageField(fileID) || missingStream(dst) {
		return errors.New("youdu: menu download requires a file ID and writer")
	}
	op := operation{
		method: http.MethodPost, path: "/cgi/session/msg/download.zip", accessToken: true,
		decode: s.client.decodeMenuDownload, replayable: true,
	}
	req := struct {
		FileID string `json:"file_id"`
	}{FileID: fileID}
	return s.client.do(ctx, op, req, &download{ctx: ctx, dst: dst}, opts...)
}

func (c *Client) decodeMenuDownload(resp *http.Response, out any) error {
	file, ok := out.(*download)
	if !ok {
		return errors.New("youdu: expected file destination")
	}
	// An error object may start with JSON whitespace. Neither whitespace nor
	// '{' starts a Base64 frame. Read only one byte before choosing the limit.
	first, err := io.ReadAll(io.LimitReader(resp.Body, 1))
	if err != nil {
		return err
	}
	if len(first) == 0 {
		return io.ErrUnexpectedEOF
	}
	body := io.MultiReader(bytes.NewReader(first), resp.Body)
	switch first[0] {
	case '{', ' ', '\t', '\r', '\n':
		return decodeDownloadError(body, resp.StatusCode)
	default:
		return protocol.DecodeZIP(file.ctx, body, file, c.config.fileLimit, c.codec)
	}
}

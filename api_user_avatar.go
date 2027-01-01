package youdu

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/addcnos/youdu/v3/internal/protocol"
)

// AvatarSize chooses which version of the account picture to download.
type AvatarSize int

const (
	AvatarLarge AvatarSize = 0
	AvatarSmall AvatarSize = 1
)

// AvatarUpload prepares an avatar for [UserService.SetAvatar] without a file
// name or known length. Use [UploadFile.WithSize] to check a known length.
func AvatarUpload(reader io.Reader) UploadFile {
	return UploadFile{Reader: reader, Size: -1}
}

func (s *userService) SetAvatar(ctx context.Context, id string, file UploadFile, opts ...RequestOption) error {
	if !validUserID(id) || missingStream(file.Reader) {
		return errors.New("youdu: avatar upload requires a user ID and reader")
	}
	c := s.client
	var upload protocol.Upload
	defer upload.Close()
	op := operation{
		method: http.MethodPost, path: "/cgi/avatar/set", accessToken: true,
		encode: func(req *http.Request, _ any) error {
			req.URL.RawQuery = url.Values{userIDParam: {id}}.Encode()
			if err := upload.Prepare(req.Context(), file.Reader, file.Size, c.config.fileLimit); err != nil {
				return err
			}
			return upload.EncodeAvatar(req, c.codec)
		},
	}
	return c.do(ctx, op, nil, nil, opts...)
}

func (s *userService) Avatar(
	ctx context.Context, id string, size AvatarSize, dst io.Writer, opts ...RequestOption,
) error {
	if !validUserID(id) || missingStream(dst) {
		return errors.New("youdu: avatar download requires a user ID and writer")
	}
	if size != AvatarLarge && size != AvatarSmall {
		return errors.New("youdu: invalid avatar size")
	}
	op := operation{
		method: http.MethodGet, path: "/cgi/avatar/get", accessToken: true,
		decode: s.client.decodeDownload, replayable: true,
	}
	query := url.Values{userIDParam: {id}, "size": {strconv.Itoa(int(size))}}
	file := download{ctx: ctx, dst: dst, kind: protocol.AvatarFile}
	return s.client.do(ctx, op, query, &file, opts...)
}

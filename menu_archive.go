package youdu

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

// Archive contains an export in the order recorded in chat.json.
// Files maps attachment IDs to their uncompressed bytes. It remains usable
// after the ZIP is closed. ForwardedAt retains the server's local time string.
type Archive struct {
	Messages    []ArchiveMessage
	Files       map[string][]byte
	Forwarder   string
	ForwardedAt string
}

// ArchiveMessageType identifies the format of an exported message.
type ArchiveMessageType int

const (
	ArchiveMessageText  ArchiveMessageType = 0 // Text and emoji.
	ArchiveMessageMixed ArchiveMessageType = 1 // Text, emoji and images.
	ArchiveMessageFile  ArchiveMessageType = 3 // A file attachment.
)

// ArchiveMessage holds either ordered Parts or a single File.
// SentAt is the UTC time corresponding to SendTime in Unix milliseconds.
type ArchiveMessage struct {
	ID        int64
	SessionID string
	Sender    string
	SentAt    time.Time
	Type      ArchiveMessageType
	Parts     []ArchivePart
	File      *ArchiveFile
}

// ArchivePart preserves a text, emoji or image segment in a message.
type ArchivePart struct {
	Text  string
	Emoji string
	Image *ArchiveImage
}

// ArchiveFile describes an attachment. Look up ID in [Archive.Files].
// Name is a display name supplied by the sender and may be unsafe as a path.
type ArchiveFile struct {
	ID   string
	Name string
	Size int64
}

// ArchiveImage adds pixel dimensions and animation metadata to an attachment.
type ArchiveImage struct {
	ArchiveFile
	Width  int
	Height int
	IsGIF  bool
}

// ReadArchive reads a menu ZIP of size bytes without extracting files to disk.
// maxExpanded must be positive and limits the total uncompressed bytes of
// chat.json and all attachments. The ZIP directory and decoded Go values use
// additional memory. The caller owns src. On error no partial archive is returned.
func ReadArchive(src io.ReaderAt, size, maxExpanded int64) (*Archive, error) {
	if missingStream(src) || size <= 0 || maxExpanded <= 0 {
		return nil, errors.New("youdu: expected a ZIP reader, positive size and expansion limit")
	}
	// File.Open follows offsets from the ZIP directory on the underlying
	// ReaderAt. Keep those reads inside this ZIP even if src holds more data.
	zr, err := zip.NewReader(io.NewSectionReader(src, 0, size), size)
	if err != nil {
		return nil, err
	}
	archive := &Archive{Files: make(map[string][]byte)}
	remaining := maxExpanded
	for _, f := range zr.File {
		if f.Name == "file/" && f.Mode().Type() == fs.ModeDir && f.UncompressedSize64 == 0 {
			continue
		}
		if !f.Mode().IsRegular() {
			return nil, errors.New("youdu: unexpected archive entry type")
		}
		data, err := readArchiveEntry(f, remaining)
		if err != nil {
			return nil, err
		}
		remaining -= int64(len(data))
		if err := archive.addEntry(f.Name, data); err != nil {
			return nil, err
		}
	}
	if archive.Messages == nil {
		return nil, errors.New("youdu: missing chat.json")
	}
	return archive, nil
}

func readArchiveEntry(f *zip.File, remaining int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(remaining) {
		return nil, errors.New("youdu: archive expansion limit exceeded")
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	// Read through EOF for ZIP checksum validation even at the exact limit.
	data, err := io.ReadAll(io.LimitReader(r, min(remaining, math.MaxInt64-1)+1))
	closeErr := r.Close()
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > remaining {
		return nil, errors.New("youdu: archive expansion limit exceeded")
	}
	return data, closeErr
}

func (a *Archive) addEntry(name string, data []byte) error {
	if name == "chat.json" {
		if a.Messages != nil {
			return errors.New("youdu: duplicate chat.json")
		}
		return a.readChat(data)
	}
	// Youdu stores attachments as file/<ID>.<extension>. Never clean an
	// unsafe path into a valid one or let a second entry shadow an ID.
	filename, ok := strings.CutPrefix(name, "file/")
	if !ok || !fs.ValidPath(name) || strings.ContainsAny(filename, "/\\:\x00") {
		return errors.New("youdu: invalid archive entry path")
	}
	id := strings.TrimSuffix(filename, path.Ext(filename))
	if id == "" || id == "." || id == ".." {
		return errors.New("youdu: invalid archive attachment ID")
	}
	if _, found := a.Files[id]; found {
		return errors.New("youdu: duplicate archive attachment ID")
	}
	a.Files[id] = data
	return nil
}

func (a *Archive) readChat(data []byte) error {
	var chat struct {
		ChatMsgList json.RawMessage
		CustomAttr  struct {
			Forwarder string
			DateTime  string
			Date      string `json:"date_time"`
		}
	}
	if !utf8.Valid(data) || json.Unmarshal(data, &chat) != nil || chat.ChatMsgList == nil {
		return errors.New("youdu: invalid chat.json")
	}
	a.Forwarder = chat.CustomAttr.Forwarder
	a.ForwardedAt = chat.CustomAttr.Date
	if a.ForwardedAt == "" {
		a.ForwardedAt = chat.CustomAttr.DateTime
	}
	var err error
	a.Messages, err = decodeArchiveList(chat.ChatMsgList, "ChatMsgList", archiveMessageJSON.decode)
	if err != nil {
		return fmt.Errorf("youdu: %w", err)
	}
	return nil
}

// Validate each item as it arrives. A long list of tiny invalid objects
// must not allocate a full slice of wire structs before the first error.
func decodeArchiveList[W, T any](raw json.RawMessage, name string, decode func(W) (T, error)) ([]T, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if token, err := dec.Token(); err != nil || token != json.Delim('[') {
		return nil, fmt.Errorf("expected %s array", name)
	}
	items := []T{}
	for dec.More() {
		var wire W
		if err := dec.Decode(&wire); err != nil {
			return nil, fmt.Errorf("invalid %s[%d]", name, len(items))
		}
		item, err := decode(wire)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", name, len(items), err)
		}
		items = append(items, item)
	}
	// The enclosing json.Unmarshal already validated the complete array.
	return items, nil
}

type archiveMessageJSON struct {
	SessionID string
	Sender    string
	MsgID     int64
	SendTime  *int64
	Content   string
}

func (item archiveMessageJSON) decode() (ArchiveMessage, error) {
	msg := ArchiveMessage{ID: item.MsgID, SessionID: item.SessionID, Sender: item.Sender}
	if item.SendTime != nil {
		msg.SentAt = time.UnixMilli(*item.SendTime).UTC()
	}
	if err := msg.decodeContent(item.Content); err != nil {
		return ArchiveMessage{}, err
	}
	return msg, nil
}

type archiveImageJSON struct {
	ArchiveFile
	Width  int
	Height int
	IsGIF  int
}

type archivePartJSON struct {
	Txt string
	Em  string
	Img archiveImageJSON
}

func (part archivePartJSON) decode() (ArchivePart, error) {
	p := ArchivePart{Text: part.Txt, Emoji: part.Em}
	// Youdu includes an all-zero image placeholder for text and emoji.
	img := part.Img
	if img == (archiveImageJSON{}) {
		if p.Text == "" && p.Emoji == "" {
			return ArchivePart{}, errors.New("empty message part")
		}
		return p, nil
	}
	if !validMessageField(img.ID) || img.Size < 0 || img.Width < 0 || img.Height < 0 {
		return ArchivePart{}, errors.New("invalid image attachment")
	}
	p.Image = &ArchiveImage{
		ArchiveFile: img.ArchiveFile, Width: img.Width, Height: img.Height, IsGIF: img.IsGIF != 0,
	}
	return p, nil
}

func (m *ArchiveMessage) decodeContent(encoded string) error {
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return errors.New("invalid Base64 content")
	}
	var content struct {
		MsgType *ArchiveMessageType
		Text    json.RawMessage
		ArchiveFile
	}
	if !utf8.Valid(data) || json.Unmarshal(data, &content) != nil || content.MsgType == nil {
		return errors.New("invalid message content")
	}
	m.Type = *content.MsgType
	switch m.Type {
	case ArchiveMessageText, ArchiveMessageMixed:
		m.Parts, err = decodeArchiveList(content.Text, "text", archivePartJSON.decode)
		if err != nil {
			return err
		}
		if len(m.Parts) == 0 {
			return errors.New("missing message parts")
		}
	case ArchiveMessageFile:
		if !validMessageField(content.ID) || content.Size < 0 {
			return errors.New("invalid file attachment")
		}
		m.File = new(content.ArchiveFile)
	default:
		return errors.New("unsupported archive message type")
	}
	return nil
}

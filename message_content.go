package youdu

import "slices"

// AppMessage is content accepted by [MessageService.Send] and [Send]. Build one with
// [Text], [Image], [File], [Link], [News], [ExternalLinks], [System], [IncomingSMS]
// or [Mail]. The SDK sets the message type and adds recipients separately.
type AppMessage interface {
	SendContent
	appMessage()
}

// SessionMessage is content accepted by [SessionService.Send]. Use [Text],
// [Image], [SessionFile], [Voice] or [Video]. Text and images can also be
// sent with [MessageService.Send].
type SessionMessage interface {
	sessionMessage()
}

// TextContent holds the text of a message, including any emoji and line breaks.
type TextContent struct {
	Content string `json:"content"`
}

func (TextContent) appMessage() {}

func (TextContent) sessionMessage() {}

// Text creates a message from non-blank UTF-8 text. The SDK sends the text
// unchanged. For application messages, Youdu documents a limit of 600
// characters and truncates longer messages on the server.
func Text(content string) TextContent {
	return TextContent{Content: content}
}

// ImageContent references an uploaded image.
type ImageContent struct {
	MediaID string `json:"media_id"`
}

func (ImageContent) appMessage() {}

func (ImageContent) sessionMessage() {}

// Image creates a message from the media ID returned by an image upload.
func Image(mediaID string) ImageContent {
	return ImageContent{MediaID: mediaID}
}

// FileContent references an uploaded file in an application message.
type FileContent struct {
	MediaID string `json:"media_id"`
}

func (FileContent) appMessage() {}

// File creates a message from the media ID returned by a file upload.
func File(mediaID string) FileContent {
	return FileContent{MediaID: mediaID}
}

// SessionFileContent references an uploaded file in a conversation.
type SessionFileContent struct {
	MediaID string `json:"media_id"`
	Name    string `json:"name"`
	Size    int64  `json:"size"` // File size in bytes, including zero for an empty file.
}

func (SessionFileContent) sessionMessage() {}

// SessionFile creates a file message with its display name and size in bytes.
// For an application message, use [File].
func SessionFile(mediaID, name string, size int64) SessionFileContent {
	return SessionFileContent{MediaID: mediaID, Name: name, Size: size}
}

// VoiceContent references a voice recording in a conversation.
type VoiceContent struct {
	MediaID string `json:"media_id"`
}

func (VoiceContent) sessionMessage() {}

// Voice creates a voice message from an uploaded recording's media ID.
func Voice(mediaID string) VoiceContent {
	return VoiceContent{MediaID: mediaID}
}

// VideoContent references a video in a conversation.
type VideoContent struct {
	MediaID string `json:"media_id"`
}

func (VideoContent) sessionMessage() {}

// Video creates a video message from an uploaded video's media ID.
func Video(mediaID string) VideoContent {
	return VideoContent{MediaID: mediaID}
}

// LinkContent is a titled link. By default the Youdu client opens URL directly.
type LinkContent struct {
	Title string
	URL   string
	SSO   bool
}

func (LinkContent) appMessage() {}

// Link creates a link with a title of at most 64 characters.
func Link(title, url string) LinkContent {
	return LinkContent{Title: title, URL: url}
}

// WithSSO returns a copy that asks the Youdu client to append userName and
// token to the URL for single sign-on. Use only with a trusted destination.
func (l LinkContent) WithSSO() LinkContent {
	l.SSO = true
	return l
}

// Article is one item in [News]. Title, CoverMediaID and Content are required.
// Youdu truncates the title, body and optional digest to 64, 600 and 120
// characters respectively. ShowCover also displays the cover in the body.
type Article struct {
	Title        string
	CoverMediaID string
	Content      string
	Digest       string
	ShowCover    bool
}

// NewsContent holds articles in display order.
type NewsContent struct {
	Articles []Article
}

func (NewsContent) appMessage() {}

// News creates a message with a copy of one to five articles.
func News(articles ...Article) NewsContent {
	return NewsContent{Articles: slices.Clone(articles)}
}

// ExternalLink is a link with a cover image. Title (up to 64 characters),
// URL and CoverMediaID are required. Youdu truncates Digest to 120 characters.
type ExternalLink struct {
	Title        string `json:"title"`
	URL          string `json:"url"`
	CoverMediaID string `json:"media_id"`
	Digest       string `json:"digest,omitempty"`
}

// ExternalLinksContent holds external links in display order.
type ExternalLinksContent struct {
	Links []ExternalLink
}

func (ExternalLinksContent) appMessage() {}

// ExternalLinks creates a message with a copy of one to five links.
func ExternalLinks(links ...ExternalLink) ExternalLinksContent {
	return ExternalLinksContent{Links: slices.Clone(links)}
}

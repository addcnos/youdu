package youdu

// AppMessage is content accepted by [MessageService.Send]. Use [Text] to
// construct a text message. The SDK supplies its message type and recipients.
type AppMessage interface {
	appMessage()
}

// TextContent holds the text of a message, including any emoji and line breaks.
type TextContent struct {
	Content string `json:"content"`
}

func (TextContent) appMessage() {}

// Text creates a message from non-blank UTF-8 text. The SDK sends the text
// unchanged. Youdu documents a limit of 600 characters and truncates longer
// messages on the server.
func Text(content string) TextContent {
	return TextContent{Content: content}
}

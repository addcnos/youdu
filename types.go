package youdu

type msgType string

const (
	msgTypeText   msgType = "text"
	msgTypeImage  msgType = "image"
	msgTypeFile   msgType = "file"
	msgTypeMpNews msgType = "mpnews"
	msgTypeLink   msgType = "link"
	msgTypeExLink msgType = "exlink"
	msgTypeVoice  msgType = "voice"
	msgTypeVideo  msgType = "video"
	msgTypeSysMsg msgType = "sysMsg"
	msgTypeSMS    msgType = "sms"
	msgTypeMail   msgType = "mail"
)

package youdu

import "github.com/addcnos/youdu/v3/internal/crypto"

// Client sends requests for one Youdu application.
type Client struct {
	Auth         AuthService
	Departments  DepartmentService
	Groups       GroupService
	Media        MediaService
	Menus        MenuService
	Messages     MessageService
	Organization OrganizationService
	Sessions     SessionService
	SSO          SSOService
	Users        UserService

	config config
	codec  *crypto.Codec
}

// NewClient validates the application settings without contacting the server.
// baseURL is an HTTP or HTTPS URL with an optional reverse proxy path.
// buin is the positive enterprise ID. appID and the Base64-encoded AES key
// must belong to the same application.
//
// Clients share a standard HTTP client that does not follow redirects.
// [WithHTTPClient] supplies a custom client without changing the SDK's
// retry policy. Options are applied in order and the first error stops
// construction.
func NewClient(baseURL string, buin int, appID, aesKey string, opts ...Option) (*Client, error) {
	cfg, err := newConfig(baseURL, buin, appID, opts)
	if err != nil {
		return nil, err
	}
	codec, err := crypto.New(aesKey, cfg.appID)
	if err != nil {
		return nil, err
	}
	c := &Client{config: cfg, codec: codec}
	if c.config.tokenProvider == nil {
		c.config.tokenProvider = &cachedTokenProvider{client: c}
	}
	c.Auth = &authService{client: c}
	c.Departments = &departmentService{client: c}
	c.Groups = &groupService{client: c}
	c.Media = &mediaService{client: c}
	c.Menus = &menuService{client: c}
	c.Messages = &messageService{client: c}
	c.Organization = &organizationService{client: c}
	c.Sessions = &sessionService{client: c}
	c.SSO = &ssoService{client: c}
	c.Users = &userService{client: c}
	return c, nil
}

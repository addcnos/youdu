package youdu

// UserState is a user's activation state in the directory.
type UserState int

const (
	// UserDisabled identifies a disabled account.
	UserDisabled UserState = -1
	// UserUnactivated identifies an account awaiting activation.
	UserUnactivated UserState = 0
	// UserAuthorized identifies an authorized account.
	UserAuthorized UserState = 1
)

func (state UserState) valid() bool {
	return state == UserDisabled || state == UserUnactivated || state == UserAuthorized
}

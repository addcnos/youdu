package youdu

// EnableState is a user's activation state in the directory.
type EnableState int

const (
	// EnableForbidState disables the account.
	EnableForbidState EnableState = -1
	// EnableUnactivatedState identifies an account awaiting activation.
	EnableUnactivatedState EnableState = 0
	// EnableAuthorizedState identifies an authorized account.
	EnableAuthorizedState EnableState = 1
)

func (state EnableState) valid() bool {
	return state == EnableForbidState || state == EnableUnactivatedState || state == EnableAuthorizedState
}

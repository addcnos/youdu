package youdu

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxUsers       = 1000
	maxDepartments = 100
	allDepartments = "0"
)

// Recipient selects application message recipients. Use [ToUser], [ToUsers],
// [ToDepartments], [ToAll] or, for mail, [ToEmails]. The zero value is invalid.
// [MessageService.Send] checks the selection before obtaining a token.
type Recipient struct {
	users           string
	emails          string
	departments     string
	departmentCount int
	err             error
}

// ToUser selects a single account. Use [ToUsers] for multiple accounts.
func ToUser(account string) Recipient {
	return ToUsers(account)
}

// ToUsers selects between 1 and 1000 accounts. Pass each account separately.
// Empty accounts and accounts containing the "|" separator are invalid.
func ToUsers(accounts ...string) Recipient {
	users, err := joinAccounts(accounts)
	return Recipient{users: users, err: err}
}

// ToEmails selects 1 to 1000 mailbox accounts for [Mail]. Pass one account
// per argument. Use [ToUsers] instead when you have Youdu user accounts.
// Mailbox recipients cannot be combined with departments.
func ToEmails(emails ...string) Recipient {
	addresses, err := joinAccounts(emails)
	return Recipient{emails: addresses, err: err}
}

func joinAccounts(accounts []string) (string, error) {
	if len(accounts) == 0 || len(accounts) > maxUsers {
		return "", errors.New("youdu: expected 1 to 1000 recipient accounts")
	}
	for _, account := range accounts {
		if !validAccount(account) {
			return "", errors.New("youdu: invalid recipient account")
		}
	}
	return strings.Join(accounts, "|"), nil
}

func validAccount(account string) bool {
	return strings.TrimSpace(account) != "" && !strings.Contains(account, "|") && utf8.ValidString(account)
}

// ToDepartments selects between 1 and 100 departments by positive ID.
// Use [ToAll] to address the entire organization.
func ToDepartments(ids ...int) Recipient {
	return Recipient{}.WithDepartments(ids...)
}

// WithDepartments returns a new selection with the given departments added.
// Each call must add at least one positive ID. The combined limit is 100.
// Adding departments to [ToAll] or [ToEmails] makes the selection invalid.
func (r Recipient) WithDepartments(ids ...int) Recipient {
	if r.err != nil {
		return r
	}
	if r.departments == allDepartments {
		return Recipient{err: errors.New("youdu: cannot combine ToAll with departments")}
	}
	if r.emails != "" {
		return Recipient{err: errors.New("youdu: cannot combine mailbox accounts with departments")}
	}
	if len(ids) == 0 || len(ids) > maxDepartments-r.departmentCount {
		return Recipient{err: errors.New("youdu: expected 1 to 100 departments")}
	}
	var departments strings.Builder
	departments.WriteString(r.departments)
	for _, id := range ids {
		if id <= 0 {
			return Recipient{err: errors.New("youdu: department ID must be positive, use ToAll for everyone")}
		}
		if departments.Len() > 0 {
			departments.WriteByte('|')
		}
		departments.WriteString(strconv.Itoa(id))
	}
	r.departments = departments.String()
	r.departmentCount += len(ids)
	return r
}

// ToAll selects every member of the organization.
func ToAll() Recipient {
	return Recipient{departments: allDepartments}
}

func (r Recipient) validate() error {
	if r.err != nil {
		return r.err
	}
	if r.users == "" && r.departments == "" && r.emails == "" {
		return errors.New("youdu: missing message recipient")
	}
	return nil
}

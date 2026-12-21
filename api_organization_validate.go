package youdu

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

func (req ReplaceAllRequest) validate() error {
	if len(req.Users) == 0 {
		return errors.New("youdu: missing users in organization snapshot")
	}
	if req.Departments != nil && len(req.Departments) == 0 {
		return errors.New("youdu: empty department snapshot")
	}
	if req.Callback != nil && !req.Callback.valid() {
		return errors.New("youdu: invalid organization callback")
	}
	parents, err := snapshotDepartments(req.Departments)
	if err != nil {
		return err
	}
	accounts := make(map[string]bool, len(req.Users))
	mobiles := make(map[string]bool)
	for i := range req.Users {
		u := &req.Users[i]
		if err := u.validate(parents); err != nil {
			return err
		}
		if accounts[u.ID] {
			return errors.New("youdu: duplicate user ID in snapshot")
		}
		accounts[u.ID] = true
		if u.Mobile != "" {
			if mobiles[u.Mobile] {
				return errors.New("youdu: duplicate mobile in snapshot")
			}
			mobiles[u.Mobile] = true
		}
	}
	return nil
}

func (cb *OrganizationCallback) valid() bool {
	if cb.Token != "" && !validDirectoryKey(cb.Token) {
		return false
	}
	if cb.URL == "" {
		return cb.Token != ""
	}
	if !utf8.ValidString(cb.URL) || strings.Contains(cb.URL, "#") {
		return false
	}
	// Validate the whole URL before allowing a callback-specific query.
	u, err := url.Parse(cb.URL)
	if err != nil {
		return false
	}
	u.RawQuery, u.ForceQuery = "", false
	_, err = normalizeBaseURL(u.String())
	return err == nil
}

func snapshotDepartments(depts []DepartmentSnapshot) (map[int]int, error) {
	type order struct{ parent, sort int }
	parents := make(map[int]int, len(depts))
	aliases := make(map[string]bool)
	orders := make(map[order]bool)
	for _, d := range depts {
		if d.ID <= 0 || d.ParentID < 0 || !validDirectoryName(d.Name) {
			return nil, errors.New("youdu: invalid department in snapshot")
		}
		if _, ok := parents[d.ID]; ok {
			return nil, errors.New("youdu: duplicate department ID in snapshot")
		}
		parents[d.ID] = d.ParentID
		if d.Alias != "" {
			if !validDirectoryKey(d.Alias) || aliases[d.Alias] {
				return nil, errors.New("youdu: invalid or duplicate department alias")
			}
			aliases[d.Alias] = true
		}
		if d.SortID != nil {
			key := order{d.ParentID, *d.SortID}
			if orders[key] {
				return nil, errors.New("youdu: duplicate sort ID among sibling departments")
			}
			orders[key] = true
		}
	}
	return parents, validateDepartmentTree(parents)
}

func validateDepartmentTree(parents map[int]int) error {
	// Walk each edge once. Rejoining this walk is a cycle, while a prior
	// walk has already checked its path all the way to the root.
	visited := make(map[int]int, len(parents))
	for start := range parents {
		for id := start; id != 0; id = parents[id] {
			if _, ok := parents[id]; !ok {
				return errors.New("youdu: missing parent department in snapshot")
			}
			if visited[id] == start {
				return errors.New("youdu: department cycle in snapshot")
			}
			if visited[id] != 0 {
				break
			}
			visited[id] = start
		}
	}
	return nil
}

func (u *UserSnapshot) validate(parents map[int]int) error {
	fields := UpdateUserRequest{
		ID: u.ID, Name: &u.Name, Gender: &u.Gender, Mobile: &u.Mobile, Phone: &u.Phone, Email: &u.Email, DeptIDs: u.DeptIDs,
	}
	if err := fields.validate(); err != nil {
		return err
	}
	if u.AuthType != nil && !u.AuthType.valid() {
		return errors.New("youdu: invalid authentication type in snapshot")
	}
	if u.PasswordHash != "" && !validDirectoryKey(u.PasswordHash) {
		return errors.New("youdu: invalid password hash")
	}
	if len(u.DeptIDs) == 0 {
		return errors.New("youdu: missing department list")
	}
	for i, id := range u.DeptIDs {
		if _, ok := parents[id]; !ok && id != 0 && len(parents) > 0 {
			return errors.New("youdu: unknown department in snapshot")
		}
		if slices.Contains(u.DeptIDs[:i], id) {
			return errors.New("youdu: duplicate user department in snapshot")
		}
	}
	for _, detail := range u.Positions {
		if !slices.Contains(u.DeptIDs, detail.DeptID) || !utf8.ValidString(detail.Position) {
			return errors.New("youdu: invalid position in snapshot")
		}
	}
	return nil
}

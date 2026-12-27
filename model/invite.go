// Invites: a short code, shown as a QR code, with which somebody makes their own account with a role chosen for them.

package model

import (
	"crypto/rand"
	"fmt"
	"sort"
	"strings"
	"time"
)

// inviteAlphabet leaves out the letters and digits that are mistaken for one another when read aloud or typed.
const inviteAlphabet = "ABCDEFGHJKMNPQRSTVWXYZ23456789"

const inviteCodeLength = 8

// MaxInviteHours is the longest an invite may last.
const MaxInviteHours = 7 * 24

// Invite lets whoever has its code make an account. Only a hash of the code is kept.
type Invite struct {
	Id        int `db:"id"`
	CodeHash  string
	Role      Role
	Team      int
	Extra     []Permission
	Name      string // Whom it is for; the new account's name unless they give another.
	MaxUses   int
	Uses      int
	CreatedBy string
	CreatedAt time.Time
	ExpiresAt time.Time
	EndsAt    time.Time // When the accounts made with it stop by themselves; zero for never.
}

// Usable reports whether the invite can still make an account.
func (invite *Invite) Usable(now time.Time) bool {
	return invite.Uses < invite.MaxUses && now.Before(invite.ExpiresAt)
}

// NewCode makes a random code of the kind invites use, such as "K7QM4TXB".
func NewCode() (string, error) {
	code := make([]byte, 0, inviteCodeLength)
	random := make([]byte, 1)
	// Bytes past the last whole run of the alphabet are thrown away, so that every letter is as likely.
	limit := byte(256 / len(inviteAlphabet) * len(inviteAlphabet))
	for len(code) < inviteCodeLength {
		if _, err := rand.Read(random); err != nil {
			return "", err
		}
		if random[0] < limit {
			code = append(code, inviteAlphabet[int(random[0])%len(inviteAlphabet)])
		}
	}
	return string(code), nil
}

// NormalizeCode undoes what people do to a code when they type it: lower case, spaces and dashes.
func NormalizeCode(code string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return r
	}, strings.ToUpper(code))
}

// CreateInvite stores the invite and returns its code, which cannot be shown again. The caller sets the role, the
// team, the name, how often it can be used and when it expires.
func (database *Database) CreateInvite(invite *Invite) (string, error) {
	if err := CheckAccess(invite.Role, invite.Team, invite.Extra); err != nil {
		return "", err
	}
	if err := checkPersonName(invite.Name); err != nil {
		return "", err
	}
	if err := CheckEnd(invite.Role, invite.EndsAt); err != nil {
		return "", err
	}
	if invite.MaxUses < 1 || invite.MaxUses > 100 {
		return "", fmt.Errorf("an invite can be used 1 to 100 times")
	}
	if invite.Role == RoleAdmin && invite.MaxUses != 1 {
		return "", fmt.Errorf("an invite for an admin can be used only once")
	}
	code, err := NewCode()
	if err != nil {
		return "", err
	}
	invite.CodeHash = hashApiToken(code)
	return code, database.inviteTable.create(invite)
}

// GetInviteByCode returns the invite with the code if it can still be used, and otherwise nil.
func (database *Database) GetInviteByCode(code string) (*Invite, error) {
	invites, err := database.inviteTable.getAll()
	if err != nil {
		return nil, err
	}
	hash := hashApiToken(NormalizeCode(code))
	for i := range invites {
		if invites[i].CodeHash == hash && invites[i].Usable(time.Now()) {
			return &invites[i], nil
		}
	}
	return nil, nil
}

// GetOpenInvites returns the invites that can still be used, newest first, and drops the others.
func (database *Database) GetOpenInvites() ([]Invite, error) {
	invites, err := database.inviteTable.getAll()
	if err != nil {
		return nil, err
	}
	open := []Invite{}
	for _, invite := range invites {
		if invite.Usable(time.Now()) {
			open = append(open, invite)
		} else if err = database.inviteTable.delete(invite.Id); err != nil {
			return nil, err
		}
	}
	sort.Slice(open, func(i, j int) bool { return open[i].Id > open[j].Id })
	return open, nil
}

func (database *Database) UpdateInvite(invite *Invite) error {
	return database.inviteTable.update(invite)
}

func (database *Database) DeleteInvite(id int) error {
	return database.inviteTable.delete(id)
}

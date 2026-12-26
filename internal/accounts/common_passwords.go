package accounts

import (
	_ "embed"
	"slices"
	"strings"
	"sync"
)

// commonPasswordsText holds the well-known passwords that are long enough to
// pass the length rule: lower case, sorted, one per line. They come from
// SecLists (MIT, see THIRD_PARTY_NOTICES), commit
// 913b327317496d062bcc7cace524aaad8a693be2, the file
// Passwords/Common-Credentials/xato-net-10-million-passwords-1000000.txt.
// scripts/gen-common-passwords.py makes this file from it.
//
//go:embed common_passwords.txt
var commonPasswordsText string

var commonPasswords = sync.OnceValue(func() []string {
	return strings.Split(strings.TrimSuffix(commonPasswordsText, "\n"), "\n")
})

// commonPassword reports whether pw is on the list, whatever its case. The
// list is part of the program: nothing about a password leaves this server.
func commonPassword(pw string) bool {
	_, found := slices.BinarySearch(commonPasswords(), strings.ToLower(pw))
	return found
}

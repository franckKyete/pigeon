// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"cmp"
	"context"
	"fmt"
	netmail "net/mail"
	"slices"
	"strings"

	"github.com/franckKyete/pigeon/internal/provider"
)

// The settings of a mail account, beside those that every account has.
const (
	settingReceiving         = "receiving"
	settingReceivingAccepted = provider.AcceptedPrefix + "receiving"
	settingSending           = "sending"
	settingSendingAccepted   = provider.AcceptedPrefix + "sending"
	settingUser              = "user"
	settingPassword          = "password"
)

// Secrets names the settings that belong in the keyring.
func Secrets() []string { return []string{settingPassword} }

// account is the settings, read and checked.
type account struct {
	kind                               Kind
	receiving, sending                 Server
	receivingAccepted, sendingAccepted string
	user, password                     string
}

// knownSettings lists every setting a mail account can have.
var knownSettings = []string{
	provider.SettingName, provider.SettingAddress, provider.SettingSender, provider.SettingClientName,
	settingReceiving, settingReceivingAccepted, settingSending, settingSendingAccepted, settingUser, settingPassword,
}

func readAccount(s provider.Settings, kind Kind) (account, error) {
	for name := range s {
		if !slices.Contains(knownSettings, name) {
			return account{}, &provider.Failure{Err: provider.ErrSettings, Text: fmt.Sprintf("There is no setting called %q", name)}
		}
	}
	a := account{kind: kind, user: s[settingUser], password: s[settingPassword]}
	if !kind.AlwaysEncrypted {
		a.receivingAccepted, a.sendingAccepted = s[settingReceivingAccepted], s[settingSendingAccepted]
	}
	if err := checkAddress(s[provider.SettingAddress]); err != nil {
		return a, err
	}
	var err error
	if a.receiving, err = receiving.parse(s[settingReceiving]); err != nil {
		return a, err
	}
	if a.sending, err = sending.parse(s[settingSending]); err != nil {
		return a, err
	}
	if a.user == "" {
		a.user = s[provider.SettingAddress]
	}
	if a.password == "" {
		return a, &provider.Failure{Err: provider.ErrSettings, Text: "The password is missing"}
	}
	return a, nil
}

func checkAddress(address string) error {
	parsed, err := netmail.ParseAddress(address)
	if err != nil || parsed.Address != address || hostName(domainOf(address)) == "" {
		return &provider.Failure{Err: provider.ErrSettings, Text: fmt.Sprintf("%q isn't an email address", address)}
	}
	return nil
}

func domainOf(address string) string { return address[strings.LastIndexByte(address, '@')+1:] }

// Form asks for the address first, then for the rest, with the servers that the
// mail domain publishes as suggestions. The user sees them before the password
// goes there, because the domain's answer could be forged.
func Form(ctx context.Context, s provider.Settings) ([]provider.Field, error) {
	address, ok := s[provider.SettingAddress]
	if !ok {
		return []provider.Field{{Name: provider.SettingAddress, Label: "Email address"}}, nil
	}
	if err := checkAddress(address); err != nil {
		return nil, err
	}
	_, hasIn := s[settingReceiving]
	_, hasOut := s[settingSending]
	var found published
	if !hasIn || !hasOut {
		found = lookUp(ctx, hostName(domainOf(address)), address)
	}
	return missing(s, address, found), nil
}

// missing are the fields without an answer, with what was found as suggestions.
func missing(s provider.Settings, address string, found published) []provider.Field {
	var ask []provider.Field
	for _, f := range []provider.Field{
		{Name: settingReceiving, Label: "Receiving server", Hint: serverHint(found.receiving, "IMAP, such as imap.example.org"), Value: found.receiving},
		{Name: settingSending, Label: "Sending server", Hint: serverHint(found.sending, "SMTP, such as smtp.example.org"), Value: found.sending},
		{Name: settingUser, Label: "User name", Value: cmp.Or(found.user, address)},
		{Name: settingPassword, Label: "Password", Secret: true},
	} {
		if _, answered := s[f.Name]; !answered {
			ask = append(ask, f)
		}
	}
	return ask
}

// serverHint says when the search failed, because an empty suggestion alone
// looks as if there had been none.
func serverHint(found, example string) string {
	if found == "" {
		return "not found automatically; " + example
	}
	return example
}

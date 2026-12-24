// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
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
	settingReceivingAccepted = "receiving_accepted"
	settingSending           = "sending"
	settingSendingAccepted   = "sending_accepted"
	settingUser              = "user"
	settingPassword          = "password"
)

// Secrets names the settings that belong in the keyring.
func Secrets() []string { return []string{settingPassword} }

// account is the settings, read and checked.
type account struct {
	receiving, sending                 Server
	receivingAccepted, sendingAccepted string
	user, password                     string
}

// known lists every setting a mail account can have.
var known = []string{
	provider.SettingName, provider.SettingAddress, provider.SettingSender,
	settingReceiving, settingReceivingAccepted, settingSending, settingSendingAccepted, settingUser, settingPassword,
}

func readAccount(s provider.Settings) (account, error) {
	for name := range s {
		if !slices.Contains(known, name) {
			return account{}, &provider.Failure{Err: provider.ErrSettings, Text: fmt.Sprintf("There is no setting called %q", name)}
		}
	}
	a := account{
		receivingAccepted: s[settingReceivingAccepted], sendingAccepted: s[settingSendingAccepted],
		user: s[settingUser], password: s[settingPassword],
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
	if err != nil || parsed.Address != address || !isHostName(strings.ToLower(domainOf(address))) {
		return &provider.Failure{Err: provider.ErrSettings, Text: fmt.Sprintf("%q isn't an email address", address)}
	}
	return nil
}

func domainOf(address string) string { return address[strings.LastIndexByte(address, '@')+1:] }

// Form asks for the address first, then for the rest, with the servers that the
// mail domain publishes as suggestions. The user sees them before the password
// goes there, because the domain's answer could be forged.
func Form(ctx context.Context, s provider.Settings) (provider.Settings, []provider.Field, error) {
	address, ok := s[provider.SettingAddress]
	if !ok {
		return s, []provider.Field{{Name: provider.SettingAddress, Label: "Email address"}}, nil
	}
	if err := checkAddress(address); err != nil {
		return s, nil, err
	}
	_, hasIn := s[settingReceiving]
	_, hasOut := s[settingSending]
	var found published
	if !hasIn || !hasOut {
		found = lookUp(ctx, domainOf(address), address)
	}
	var ask []provider.Field
	for _, f := range []provider.Field{
		{Name: settingReceiving, Label: "Receiving server", Hint: "IMAP, such as imap.example.org", Value: found.receiving},
		{Name: settingSending, Label: "Sending server", Hint: "SMTP, such as smtp.example.org", Value: found.sending},
		{Name: settingUser, Label: "User name", Value: orElse(found.user, address)},
		{Name: settingPassword, Label: "Password", Secret: true},
	} {
		if _, answered := s[f.Name]; !answered {
			ask = append(ask, f)
		}
	}
	return s, ask, nil
}

func orElse(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

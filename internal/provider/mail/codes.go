// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"errors"
	"fmt"
	"slices"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-smtp"

	"github.com/franckKyete/pigeon/internal/logs"
)

// codes are the standard codes in a server's refusal. Only these are logged,
// because a server could put anything in their place.
var codes = []imap.ResponseCode{
	imap.ResponseCodeAlert, imap.ResponseCodeAlreadyExists, imap.ResponseCodeAuthenticationFailed,
	imap.ResponseCodeAuthorizationFailed, imap.ResponseCodeBadCharset, imap.ResponseCodeCannot,
	imap.ResponseCodeClientBug, imap.ResponseCodeContactAdmin, imap.ResponseCodeCorruption,
	imap.ResponseCodeExpired, imap.ResponseCodeInUse, imap.ResponseCodeLimit,
	imap.ResponseCodeNonExistent, imap.ResponseCodeNoPerm, imap.ResponseCodeOverQuota,
	imap.ResponseCodeParse, imap.ResponseCodePrivacyRequired, imap.ResponseCodeServerBug,
	imap.ResponseCodeTryCreate, imap.ResponseCodeUnavailable,
}

func init() { logs.Codes(codeOf) }

// codeOf is the code with which a server refused something, or empty.
func codeOf(err error) string {
	var receiving *imap.Error
	if errors.As(err, &receiving) {
		if slices.Contains(codes, receiving.Code) {
			return string(receiving.Code)
		}
		return "refused without a known code"
	}
	var sending *smtp.SMTPError
	if errors.As(err, &sending) {
		return fmt.Sprintf("code %d", sending.Code)
	}
	return ""
}

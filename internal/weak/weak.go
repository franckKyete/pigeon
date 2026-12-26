// SPDX-License-Identifier: GPL-3.0-only

// Package weak switches single protections off, so that a test can see that it
// fails without them. In a normal build nothing can be switched off.
package weak

// Protection is something that keeps mail from being lost or repeated.
type Protection string

const (
	ReplyLimit   Protection = "a server that stays silent is given up on"
	FullCheck    Protection = "everything is compared regularly"
	Again        Protection = "a lost connection is opened again"
	Live         Protection = "the server reports new mail at once"
	SecondLook   Protection = "mail that comes just before listening is found soon"
	StillThere   Protection = "a message that is gone while it is read isn't stored"
	WakeUp       Protection = "connections are renewed after sleep"
	CatchUp      Protection = "popups wait until all accounts are back"
	Together     Protection = "mail and position are stored together"
	KnownBefore  Protection = "an email is recognised when it comes back"
	OneSignIn    Protection = "a refused password is sent only once"
	WholeText    Protection = "an empty answer isn't taken for an empty email"
	RightEmail   Protection = "an email is only opened once aerc confirms that it is selected"
	PlainValues  Protection = "what could run code is never put into a command"
	InboxLook    Protection = "an older look at the inbox takes nothing back"
	PublicOnly   Protection = "pictures are never loaded from a private address"
	AskFirst     Protection = "a suspicious link is only opened after a yes"
	PlainNames   Protection = "a file name can't lead elsewhere or hide what the file is"
	NoPrograms   Protection = "a file that would run as a program isn't started"
	OnlyInMemory Protection = "an opened file is never written to a disk"
	KeepOthers   Protection = "saving never replaces a file"
	OnlyWhole    Protection = "a file that isn't whole isn't kept"
)

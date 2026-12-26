// SPDX-License-Identifier: GPL-3.0-only

// Package provider is the only thing the rest of pigeon knows about a service.
package provider

import (
	"context"
	"errors"
	"io"
	"time"
)

// Provider is one messaging service: Gmail, IMAP, Slack.
type Provider interface {
	Name() string
	// Form returns what the user still has to be asked, with suggestions that can
	// be found out from the settings so far. Once those are known it is called
	// again, until nothing is left. A setting that is there but empty counts as
	// answered.
	Form(ctx context.Context, s Settings) ([]Field, error)
	// Secrets names the settings that are kept only in the keyring.
	Secrets() []string
	// Check signs in once and names the provider that fits, which may be another
	// one. It returns *NeedsYes if the user has to accept something first.
	Check(ctx context.Context, s Settings) (providerName string, err error)
	Open(ctx context.Context, s Settings) (Account, error)
}

// Account is one signed-in identity. Every provider implements all of it.
// Methods not listed by Supports return ErrNotSupported.
type Account interface {
	Supports() []Feature
	Limits() Limits // last known; asked again by the provider when it connects

	// Sync runs until ctx ends. The provider owns its connections, reconnects
	// by itself, and continues from the last position the sink stored.
	Sync(ctx context.Context, from Position, sink Sink) error
	// Wake says that connections have probably died, because the computer slept or
	// changed networks. Sync then connects again at once, without testing them.
	Wake()
	// OpenFolder and Complete hand what they find to the sink of Sync, which has
	// stored it before they return.
	OpenFolder(ctx context.Context, f FolderID, page Cursor) (Page, error)
	// What is asked for, such as Body, needs Sync to be running and never makes it
	// wait. Without a connection it returns ErrOffline.
	Complete(ctx context.Context, c ConversationKey) ([]Message, error)
	Body(ctx context.Context, m MessageID) (Body, error)
	Attachment(ctx context.Context, m MessageID, part string) (io.ReadCloser, error)
	SetRead(ctx context.Context, m []MessageID, read bool) error
	// Send hands the message over for every recipient or for none. It returns:
	//   nil               accepted, and the service keeps a copy
	//   ErrCopyNotSaved   accepted, but no copy was saved: call SaveSent, never Send
	//   *SendError        refused: nobody got it
	//   ErrTooLarge       refused for its size: nobody got it, the user removes something
	//   ErrOffline, ErrSignIn   not handed over: nobody got it
	//   ErrUnconfirmed    unclear: ask the user, never resend
	// The core treats any other error as ErrUnconfirmed.
	Send(ctx context.Context, o Outgoing) error

	// FindSent looks for a sent message by its Outgoing.Global. True proves it was
	// sent. False proves nothing. Asked when pigeon doesn't know, such as for an
	// unconfirmed message, or one that has waited since before pigeon started.
	FindSent(ctx context.Context, global string) (bool, error)
	// SaveSent stores the copy of a message that was already sent, unless the
	// service has one. It never sends, and repeating it is safe.
	SaveSent(ctx context.Context, o Outgoing) error

	// Archive, Move and Delete act on what is still in place, so repeating one
	// after a lost connection is safe. A message that arrived after the last batch
	// the sink stored stays where it is.
	Archive(ctx context.Context, c ConversationKey) error
	Move(ctx context.Context, c ConversationKey, from, to FolderID) error
	Delete(ctx context.Context, c ConversationKey) error
	// SaveDraft returns ErrTooLarge if the service refuses the size.
	SaveDraft(ctx context.Context, d Outgoing, replaces MessageID) (MessageID, error)
	DiscardDraft(ctx context.Context, m MessageID) error
	// Search finds messages outside Trash, Spam and drafts, a page at a time. Like
	// OpenFolder it has them stored before it returns. An error other than
	// ErrOffline or ErrSignIn can come with a page: some of the mail couldn't be
	// searched, and Next goes on with the rest. ErrCannotRun: skip and say so.
	Search(ctx context.Context, q Query, page Cursor) (Page, error)
	// Original returns the complete message as the service stores it, for mail the
	// raw email with attachments. It never marks the message as read.
	Original(ctx context.Context, m MessageID) (io.ReadCloser, error)
	// LeaveWays returns the ways to leave the mailing list that sent m, best first.
	// It sends the sender nothing. A request the provider can't prove genuine is
	// left out. The core shows one way, asks the user, and carries it out.
	LeaveWays(ctx context.Context, m MessageID) ([]Leave, error)
}

// Sink is the core's side. Apply returns once the changes and the position are
// stored together, so a crash can neither lose nor repeat mail.
type Sink interface {
	Apply(ctx context.Context, b Batch) error
	Status(s Status, err error)
	// Stored returns every message that Apply has kept for this account, so that
	// the provider can compare them with the service after a restart.
	Stored(ctx context.Context) ([]Stored, error)
	// Since is the age limit: older messages outside the inbox aren't kept. It
	// moves on with time.
	Since() time.Time
}

// Stored is what a provider gets back about a message.
type Stored struct {
	ID           MessageID
	Global       string
	Conversation ConversationKey
	Places       []Place
	References   []string
}

// Batch is a set of changes. The provider can't tell a new message from one that
// came back from a folder it doesn't watch, so the core remembers what it has
// announced.
type Batch struct {
	Messages []Message // new to the core, or edited: a known ID gets the new content
	Updates  []Update  // known ones, with what can change
	Removed  []MessageID
	Folders  []Folder // all of the account's folders, or nil if none changed
	Position Position
	Initial  bool // part of the account's first sync: never announce these messages
	Complete bool // everything that the server had is stored now
}

// Update is the new state of a message that the core already has. A new
// Conversation value means "regrouped".
type Update struct {
	ID           MessageID
	Conversation ConversationKey
	InInbox      bool
	Places       []Place
	Read         bool
}

type Message struct {
	ID           MessageID       // unique within the account
	Global       string          // Message-ID for mail; recognises the same message again
	Conversation ConversationKey // chosen by the provider; the core keeps its own ID
	InInbox      bool            // the provider decides what "inbox" means
	Places       []Place         // one on most servers, several on Gmail or for copies
	From         Person
	To, Cc, Bcc  []Person // Bcc only on the user's own messages and drafts
	ReplyTo      []Person // where answers should go; empty means From
	ReceivedAs   string   // address it was delivered to, if the service says so; may be an unknown alias
	Bulk         bool     // newsletter, list or automatic message
	CanLeave     bool     // offers a way to leave its list; never set on mail in Spam
	References   []string // Global of the messages it follows, oldest first
	DraftKey     string   // set on drafts pigeon uploaded, see Outgoing
	Subject      string   // empty where the service has none
	Sent         time.Time
	Read, Draft  bool
	Body         *Body // nil when not downloaded
}

// Place is a folder that holds a message.
type Place struct {
	Folder FolderID
	Ref    string // finds the message in there; opaque to the core
}

type Query struct {
	Words, From, To, Subject string
	Before, After            time.Time
	UnreadOnly               bool
	Extra                    []string // filters the core doesn't know
}

// Unsupported is embedded by providers and answers for optional methods only,
// so forgetting a required one is still a compile error.
type Unsupported struct{}

func (Unsupported) FindSent(context.Context, string) (bool, error) {
	return false, ErrNotSupported
}
func (Unsupported) SaveSent(context.Context, Outgoing) error { return ErrNotSupported }

func (Unsupported) Archive(context.Context, ConversationKey) error { return ErrNotSupported }
func (Unsupported) Move(context.Context, ConversationKey, FolderID, FolderID) error {
	return ErrNotSupported
}
func (Unsupported) Delete(context.Context, ConversationKey) error { return ErrNotSupported }
func (Unsupported) SaveDraft(context.Context, Outgoing, MessageID) (MessageID, error) {
	return "", ErrNotSupported
}
func (Unsupported) DiscardDraft(context.Context, MessageID) error { return ErrNotSupported }
func (Unsupported) Search(context.Context, Query, Cursor) (Page, error) {
	return Page{}, ErrNotSupported
}

func (Unsupported) Original(context.Context, MessageID) (io.ReadCloser, error) {
	return nil, ErrNotSupported
}

func (Unsupported) LeaveWays(context.Context, MessageID) ([]Leave, error) {
	return nil, ErrNotSupported
}

var (
	ErrNotSupported = errors.New("not supported by this account")
	ErrCannotRun    = errors.New("this account cannot run this search")
	ErrTooLarge     = errors.New("the message is too large for this account")
	ErrOffline      = errors.New("offline")
	ErrSignIn       = errors.New("sign-in refused")
	ErrSettings     = errors.New("a setting is missing or wrong")
	ErrUnconfirmed  = errors.New("the server may already have accepted the message")
	ErrCopyNotSaved = errors.New("sent, but no copy was saved")
)

// The features that say that Original and Search work.
const (
	FeatureOriginal Feature = "original"
	FeatureSearch   Feature = "search"
)

// Settings that every account has. The others belong to its provider.
const (
	SettingName    = "name"    // what the user calls the account
	SettingAddress = "address" // the account's own address
	SettingSender  = "sender"  // the user's name in new messages
	// SettingClientName is what the full client calls the account, if not by its
	// name in pigeon.
	SettingClientName = "client_name"
)

// AcceptedPrefix starts the names of settings that say what the user has
// accepted. They only ever come from NeedsYes, never from a client.
const AcceptedPrefix = "accepted_"

// Field is one setting to ask the user for.
type Field struct {
	Name, Label, Hint string
	Value             string // a suggestion that the user can take over
	Optional          bool   // may stay empty
	Secret            bool   // never shown while typing, and never given out
}

// Failure adds words for the user to one of the errors above.
type Failure struct {
	Err    error
	Text   string
	Server string // the service's own words, untrusted
}

func (e *Failure) Error() string { return e.Text }
func (e *Failure) Unwrap() error { return e.Err }

// NeedsYes asks the user to accept something that is not safe. After a yes the
// core adds Accept to the settings and tries again. All names in there start with
// AcceptedPrefix.
type NeedsYes struct {
	Question string
	Yes      string // the words for the button
	Accept   Settings
}

func (e *NeedsYes) Error() string { return e.Question }

// SendError says why the service refused a message. Nobody got it.
type SendError struct {
	Reason  SendReason
	Refused []Person // with BadRecipient: the addresses the service named
	Text    string   // the service's own words, untrusted
}

func (e *SendError) Error() string { return "not sent: " + e.Text }

// SendReason tells the core what to do next, whatever the service calls it.
type SendReason int

const (
	Rejected     SendReason = iota // any other lasting refusal: the user decides
	BadRecipient                   // the user corrects or removes an address
	LimitReached                   // too many messages for now: wait, and say so
	Busy                           // a passing problem: try again by itself
)

type BlockKind int

const (
	Paragraph BlockKind = iota
	Heading
	ListItem
	Table
	PictureBlock
	Rule // a dividing line
)

const (
	Offline Status = iota
	Online
	SignInRefused // no more tries until the user signs in again
	Unsafe        // stopped before signing in, with *NeedsYes as the error
)

// Role is what a folder is for.
type Role string

const (
	Inbox   Role = "inbox"
	Archive Role = "archive"
	Trash   Role = "trash"
	Sent    Role = "sent"
	Drafts  Role = "drafts"
	Spam    Role = "spam"
)

// Suspicion says why a link asks before it is opened.
type Suspicion int

const (
	NotSuspicious  Suspicion = iota
	LooksElsewhere           // its text is the address of another site
	HasUserName              // the address contains a user name
	BareNumber               // the site is a number instead of a name
	MixedAlphabets           // the site's name mixes alphabets
)

type LeaveWay int

const (
	LeaveRequest LeaveWay = iota // one request in the background, no page
	LeaveEmail
	LeaveWeb
)

type (
	MessageID       string
	ConversationKey string
	FolderID        string
	Cursor          string
	Position        []byte // opaque to the core
	Feature         string // "archive", "move", "delete", "drafts", "search", "original", "find-sent", "save-sent", "leave"
	Status          int
	Settings        map[string]string
	Person          struct{ Name, Address string }
	Folder          struct {
		ID   FolderID
		Name string
		Role Role // empty for ordinary folders
	}
	Body struct {
		Text        string  // plain text. A service that also wants a formatted copy makes it from this
		Blocks      []Block // the same text with its formatting; empty when it has none
		Links       []Link  // where Span.Link and Picture.Link lead
		Attachments []Attachment
		Calendar    []byte // the calendar part of an invitation or answer; empty for other messages
		Unreadable  bool   // there is a text, but none of it can be shown
		Converter   int    // version of what made the blocks; 0 if nothing did
	}
	// Link is where a link leads. Everything in it is untrusted: the panel never
	// gets it as markup.
	Link struct {
		URL        string // the address as the sender wrote it, only http, https and mailto
		Site       string // the site it leads to, in its technical form (xn--...)
		Suspicious Suspicion
		Named      string // with LooksElsewhere: the site that the link's text names
	}
	Outgoing struct {
		// Global is chosen by the core when the user presses send, and stored before
		// the first attempt. For mail it becomes the Message-ID. Empty for a draft.
		Global    string
		From      Person // one of the account's own addresses
		To, Cc    []Person
		Bcc       []Person // SaveDraft keeps it; Send never shows it to anyone else
		Subject   string
		Body      Body // only Text and Calendar are used; Files carries the attachments
		Files     []File
		InReplyTo MessageID // may be stale by the time it is sent; mail builds its headers from References
		// References is the answered message's References plus its own Global, so a
		// reply still joins its conversation when that message was moved or deleted.
		References []string
		DraftKey   string // pigeon's own ID for a draft, the same in every uploaded version
	}
	// Attachment describes a received file. Its content comes from Account.Attachment.
	Attachment struct {
		Part, Name, Type string
		Size             int64
		Inline           bool // shown inside the text, such as a picture
	}
	// File is a file to send. It is pigeon's own stored copy, never
	// the original on disk, so Open works again for every try.
	File struct {
		Name, Type string
		Size       int64
		Open       func() (io.ReadCloser, error)
	}
	// Limits are in the user's terms: the provider already subtracts what
	// packing the files adds. Zero means unknown.
	Limits struct {
		Files      int64 // bytes of all files in one message together
		Recipients int
	}
	// Block is one paragraph, heading, list item, table or picture. The provider
	// converts its service's own markup into blocks; no markup leaves it.
	Block struct {
		Kind    BlockKind
		Level   int // heading 1 to 3, or depth of a list item
		Number  int // of a list item; 0 means a bullet
		Quote   int // how deeply quoted; 0 means the sender's own words
		Spans   []Span
		Rows    [][]Cell // Table only; the first row may be a header
		Header  bool     // Table only
		Folded  bool     // part of the quoted text at the end, which the panel folds
		Picture *Picture // PictureBlock only
	}
	Span struct {
		Text         string // plain characters, never markup
		Bold, Italic bool
		Link         int    // 1 is Links[0]; 0 means no link
		Colour       Colour // the sender's text colour, unchecked: the core decides what is shown
	}
	Cell []Span
	// Colour is 0xRRGGBB plus Set, so that black differs from "none".
	Colour struct {
		RGB uint32
		Set bool
	}
	// Picture is either part of the message or an address on the internet, which
	// the core loads only when the user asks.
	Picture struct {
		Part          string // for Account.Attachment
		URL           string
		Alt           string
		Width, Height int // as the sender states them; 0 means unknown
		Link          int
	}
	// Leave is one way to leave a mailing list.
	Leave struct {
		Way  LeaveWay
		URL  string            // LeaveRequest: post Form here. LeaveWeb: open this page
		Form map[string]string // LeaveRequest only
		Mail Outgoing          // LeaveEmail only, complete except for Global
	}
	Page struct {
		Messages []Message
		Next     Cursor
		// Older says of a search that all places have been looked at, and Next only
		// gives older matches.
		Older bool
	}
)

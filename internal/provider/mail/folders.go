// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/provider"
)

// marks are how servers mark folders for a purpose. They come before names,
// because names are translated.
var marks = map[imap.MailboxAttr]provider.Role{
	imap.MailboxAttrArchive: provider.Archive,
	imap.MailboxAttrDrafts:  provider.Drafts,
	imap.MailboxAttrJunk:    provider.Spam,
	imap.MailboxAttrSent:    provider.Sent,
	imap.MailboxAttrTrash:   provider.Trash,
}

// usual are the names to try for a purpose that no folder is marked for.
var usual = map[provider.Role][]string{
	provider.Archive: {"archive", "archives"},
	provider.Drafts:  {"drafts", "draft"},
	provider.Spam:    {"junk", "spam", "junk e-mail", "junk email", "bulk mail"},
	provider.Sent:    {"sent", "sent items", "sent messages", "sent mail"},
	provider.Trash:   {"trash", "deleted items", "deleted messages", "deleted", "bin"},
}

// readFolders names the folders of an account and finds out what they are for.
func readFolders(list []*imap.ListData, allIsArchive bool) []provider.Folder {
	var all []provider.Folder
	taken := map[provider.Role]bool{}
	for _, l := range list {
		if slices.Contains(l.Attrs, imap.MailboxAttrNoSelect) || slices.Contains(l.Attrs, imap.MailboxAttrNonExistent) {
			continue
		}
		f := provider.Folder{ID: provider.FolderID(l.Mailbox), Name: l.Mailbox}
		if strings.EqualFold(l.Mailbox, "INBOX") {
			f.ID, f.Name, f.Role = "INBOX", "Inbox", provider.Inbox
		}
		for _, attr := range l.Attrs {
			role, ok := marks[attr]
			if attr == imap.MailboxAttrAll && allIsArchive {
				role, ok = provider.Archive, true
			}
			if ok && f.Role == "" && !taken[role] {
				f.Role = role
			}
		}
		if f.Role != "" {
			taken[f.Role] = true
		}
		all = append(all, f)
	}
	for role, names := range usual {
		if taken[role] {
			continue
		}
		if i := findUsual(all, list, names); i >= 0 {
			all[i].Role = role
		}
	}
	slices.SortFunc(all, func(a, b provider.Folder) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return all
}

// findUsual returns the folder whose last part has one of the names, the first
// name first.
func findUsual(all []provider.Folder, list []*imap.ListData, names []string) int {
	separators := map[provider.FolderID]string{}
	for _, l := range list {
		separators[provider.FolderID(l.Mailbox)] = string(l.Delim)
	}
	for _, name := range names {
		for i, f := range all {
			last := string(f.ID)
			if sep := separators[f.ID]; sep != "\x00" {
				last = last[strings.LastIndex(last, sep)+1:] // all of it without a separator
			}
			if f.Role == "" && strings.EqualFold(last, name) {
				return i
			}
		}
	}
	return -1
}

// hidden are the folders whose messages aren't part of conversations.
func hidden(folders []provider.Folder) map[provider.FolderID]bool {
	all := map[provider.FolderID]bool{}
	for _, f := range folders {
		if f.Role == provider.Trash || f.Role == provider.Spam || f.Role == provider.Drafts {
			all[f.ID] = true
		}
	}
	return all
}

func withRole(folders []provider.Folder, role provider.Role) (provider.FolderID, bool) {
	for _, f := range folders {
		if f.Role == role {
			return f.ID, true
		}
	}
	return "", false
}

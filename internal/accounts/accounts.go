// SPDX-License-Identifier: GPL-3.0-only

// Package accounts manages the accounts: their settings in the encrypted data,
// and their secrets in the keyring. It treats every provider alike.
package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/signal"
	"github.com/franckKyete/pigeon/internal/storage"
)

// ID is an account's random number. It is what logs and the keyring call it.
type ID int64

// Account is one account without its secrets.
type Account struct {
	ID       ID
	Provider string
	Settings provider.Settings
	Main     bool
	// Revision changes whenever the account has to connect again.
	Revision int
}

// Name is what the user calls the account.
func (a Account) Name() string { return a.Settings[provider.SettingName] }

// Address is the account's own address.
func (a Account) Address() string { return a.Settings[provider.SettingAddress] }

// Keyring holds the secrets.
type Keyring interface {
	Get(ctx context.Context, name string) ([]byte, error)
	Set(ctx context.Context, name, label string, value []byte) error
	Delete(ctx context.Context, name string) error
}

// Manager manages all accounts.
type Manager struct {
	// Changed is sent after an account was added, changed or removed.
	Changed signal.Signal

	store     *storage.Storage
	keyring   Keyring
	providers []provider.Provider
	forget    Forget
	revisions revisions
	// changing keeps two changes from getting in each other's way.
	changing sync.Mutex
}

// Forget deletes what is cached for an account.
type Forget func(ctx context.Context, id ID) error

// revisions counts the changes of each account since pigeon started.
type revisions struct {
	mu sync.Mutex
	of map[ID]int
}

func (r *revisions) next(id ID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.of[id]++
}

func (r *revisions) get(id ID) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.of[id]
}

// ErrChanged means that something else changed the account at the same time.
var ErrChanged = logs.Known(errors.New("account changed meanwhile"))

// ErrNotFound means that there is no such account.
var ErrNotFound = logs.Known(errors.New("no such account"))

// New returns the manager, after finishing what a crash interrupted. The first
// provider is the one that new accounts try.
func New(ctx context.Context, store *storage.Storage, k Keyring, providers []provider.Provider, forget Forget) (*Manager, error) {
	m := &Manager{store: store, keyring: k, providers: providers, forget: forget, revisions: revisions{of: map[ID]int{}}}
	rows, err := m.query(ctx, `ready = 0`)
	if err != nil {
		return nil, err
	}
	for _, a := range rows {
		if err := m.erase(ctx, a); err != nil {
			logs.Warn("the rest of an account can't be removed yet", logs.Account(int64(a.ID)), logs.Err(err))
		}
	}
	return m, nil
}

// List returns the accounts in the order they were added.
func (m *Manager) List(ctx context.Context) ([]Account, error) { return m.query(ctx, `ready = 1`) }

// Get returns one account.
func (m *Manager) Get(ctx context.Context, id ID) (Account, error) {
	list, err := m.query(ctx, `ready = 1 AND id = ?`, id)
	if err != nil {
		return Account{}, err
	}
	if len(list) == 0 {
		return Account{}, ErrNotFound
	}
	return list[0], nil
}

func (m *Manager) query(ctx context.Context, where string, args ...any) ([]Account, error) {
	rows, err := m.store.State.QueryContext(ctx, `SELECT id, provider, settings, main FROM accounts WHERE `+where+` ORDER BY added`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []Account
	for rows.Next() {
		var a Account
		var settings []byte
		if err := rows.Scan(&a.ID, &a.Provider, &settings, &a.Main); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(settings, &a.Settings); err != nil {
			return nil, err
		}
		a.Revision = m.revisions.get(a.ID)
		all = append(all, a)
	}
	return all, rows.Err()
}

func (m *Manager) provider(name string) (provider.Provider, error) {
	for _, p := range m.providers {
		if p.Name() == name {
			return p, nil
		}
	}
	return nil, fmt.Errorf("this version has no provider for an account")
}

// fromClient refuses settings that only a question to the user may set.
func fromClient(s provider.Settings) error {
	for name := range s {
		if strings.HasPrefix(name, provider.AcceptedPrefix) {
			return &provider.Failure{Err: provider.ErrSettings, Text: "Pigeon asks before it uses an unsafe server. That can't be given as a setting"}
		}
	}
	return nil
}

// Form says what still has to be asked for a new account.
func (m *Manager) Form(ctx context.Context, s provider.Settings) ([]provider.Field, error) {
	if err := fromClient(s); err != nil {
		return nil, err
	}
	ask, err := m.providers[0].Form(ctx, s)
	if err != nil || s[provider.SettingAddress] == "" {
		return ask, err
	}
	for _, f := range []provider.Field{
		{Name: provider.SettingSender, Label: "Your name", Hint: "Shown to people you write to", Optional: true},
		{Name: provider.SettingName, Label: "Name of the account", Hint: "Such as Personal or Work", Value: s[provider.SettingAddress]},
	} {
		if _, answered := s[f.Name]; !answered {
			ask = append(ask, f)
		}
	}
	return ask, nil
}

// Ask puts a question to the user, and returns nil for a yes.
type Ask func(question, yes string) error

// check signs in, asking the user about what isn't safe. It returns the settings
// with what was accepted, and the provider that fits.
func (m *Manager) check(ctx context.Context, name string, s provider.Settings, ask Ask) (provider.Settings, string, error) {
	s = maps.Clone(s)
	for range 5 { // more questions than any provider has
		p, err := m.provider(name)
		if err != nil {
			return nil, "", err
		}
		fits, err := p.Check(ctx, s)
		var q *provider.NeedsYes
		switch {
		case errors.As(err, &q):
			if err := ask(q.Question, q.Yes); err != nil {
				return nil, "", err
			}
			maps.Copy(s, q.Accept)
		case err != nil:
			return nil, "", err
		case fits != name:
			name = fits // and let that one check too
		default:
			return s, name, nil
		}
	}
	return nil, "", errors.New("the provider keeps asking")
}

// Check only tests the settings.
func (m *Manager) Check(ctx context.Context, s provider.Settings, ask Ask) error {
	if err := fromClient(s); err != nil {
		return err
	}
	_, _, err := m.check(ctx, m.providers[0].Name(), s, ask)
	return err
}

// Add tests the settings and saves the account. The first one becomes the main
// account.
func (m *Manager) Add(ctx context.Context, s provider.Settings, ask Ask) (Account, error) {
	if err := fromClient(s); err != nil {
		return Account{}, err
	}
	if err := m.free(ctx, 0, s); err != nil {
		return Account{}, err
	}
	s, name, err := m.check(ctx, m.providers[0].Name(), s, ask)
	if err != nil {
		return Account{}, err
	}
	m.changing.Lock()
	defer m.changing.Unlock()
	if err := m.free(ctx, 0, s); err != nil { // another one may have been added meanwhile
		return Account{}, err
	}
	a := Account{Provider: name, Settings: s}
	secrets, err := m.takeSecrets(&a)
	if err != nil {
		return Account{}, err
	}
	if err := m.insert(ctx, &a); err != nil {
		return Account{}, err
	}
	crashstep.At(crashstep.AccountNoted)
	if err := m.saveSecrets(ctx, a.ID, secrets); err != nil {
		return Account{}, errors.Join(err, m.erase(context.WithoutCancel(ctx), a))
	}
	crashstep.At(crashstep.AccountSecret)
	_, err = m.store.State.ExecContext(ctx, `UPDATE accounts SET ready = 1,
		main = NOT EXISTS (SELECT 1 FROM accounts WHERE main = 1) WHERE id = ?`, a.ID)
	if err != nil {
		return Account{}, err
	}
	m.Changed.Send()
	if err := m.store.ForgetLoss(ctx); err != nil {
		logs.Warn("the message about lost data can't be dismissed", logs.Err(err))
	}
	return m.Get(ctx, a.ID)
}

// insert notes a new account under a random number that isn't taken.
func (m *Manager) insert(ctx context.Context, a *Account) error {
	settings, err := json.Marshal(a.Settings)
	if err != nil {
		return err
	}
	for {
		a.ID = ID(rand.IntN(900_000) + 100_000)
		result, err := m.store.State.ExecContext(ctx, `INSERT INTO accounts (id, added, provider, settings, ready, main)
			VALUES (?, (SELECT coalesce(max(added), 0) + 1 FROM accounts), ?, ?, 0, 0) ON CONFLICT (id) DO NOTHING`, a.ID, a.Provider, string(settings))
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 1 {
			return err
		}
	}
}

// Set changes settings of an account. Unless only its names change, the result
// is tested before it is saved.
func (m *Manager) Set(ctx context.Context, id ID, change provider.Settings, ask Ask) (Account, error) {
	if err := fromClient(change); err != nil {
		return Account{}, err
	}
	old, err := m.Get(ctx, id)
	if err != nil {
		return Account{}, err
	}
	if address, ok := change[provider.SettingAddress]; ok && address != old.Address() {
		return Account{}, &provider.Failure{Err: provider.ErrSettings, Text: "The address can't be changed. Add another account instead"}
	}
	a := old
	a.Settings = maps.Clone(old.Settings)
	maps.Copy(a.Settings, change)
	if err := m.free(ctx, id, a.Settings); err != nil {
		return Account{}, err
	}
	if !onlyNames(change) {
		full, err := m.WithSecrets(ctx, a)
		if errors.Is(err, keyring.ErrNotFound) {
			full, err = a.Settings, nil // the check says what is missing
		}
		if err != nil {
			return Account{}, err
		}
		maps.Copy(full, change)
		if a.Settings, a.Provider, err = m.check(ctx, a.Provider, full, ask); err != nil {
			return Account{}, err
		}
	}
	if _, err := m.takeSecrets(&a); err != nil {
		return Account{}, err
	}

	m.changing.Lock()
	defer m.changing.Unlock()
	// The check took a while, so what it was based on may be outdated.
	now, err := m.Get(ctx, id)
	if err != nil {
		return Account{}, err
	}
	if now.Provider != old.Provider || !maps.Equal(now.Settings, old.Settings) {
		return Account{}, ErrChanged
	}
	if err := m.free(ctx, id, a.Settings); err != nil {
		return Account{}, err
	}
	// Only a secret that was given is saved. If pigeon is stopped right after
	// that, the account keeps its other settings. At worst its server then refuses
	// the new password, and pigeon asks for it again.
	given, err := m.takeSecrets(&Account{Provider: a.Provider, Settings: change})
	if err != nil {
		return Account{}, err
	}
	if err := m.saveSecrets(ctx, id, given); err != nil {
		return Account{}, err
	}
	crashstep.At(crashstep.AccountPassword)
	settings, err := json.Marshal(a.Settings)
	if err != nil {
		return Account{}, err
	}
	if _, err := m.store.State.ExecContext(ctx, `UPDATE accounts SET provider = ?, settings = ? WHERE id = ? AND ready = 1`, a.Provider, string(settings), id); err != nil {
		return Account{}, err
	}
	if !onlyNames(change) {
		m.revisions.next(id)
	}
	m.Changed.Send()
	return m.Get(ctx, id)
}

func onlyNames(s provider.Settings) bool {
	for name := range s {
		if name != provider.SettingName && name != provider.SettingSender && name != provider.SettingClientName {
			return false
		}
	}
	return true
}

// SetMain chooses the main account.
func (m *Manager) SetMain(ctx context.Context, id ID) error {
	m.changing.Lock()
	defer m.changing.Unlock()
	if _, err := m.Get(ctx, id); err != nil {
		return err
	}
	if _, err := m.store.State.ExecContext(ctx, `UPDATE accounts SET main = (id = ?)`, id); err != nil {
		return err
	}
	m.Changed.Send()
	return nil
}

// Remove deletes an account with everything stored for it. The mailbox itself
// stays as it is. If it was the main account, the next one takes over.
func (m *Manager) Remove(ctx context.Context, id ID) error {
	m.changing.Lock()
	defer m.changing.Unlock()
	a, err := m.Get(ctx, id)
	if err != nil {
		return err
	}
	// The keyring has to be open, or the password would stay behind.
	if _, err := m.WithSecrets(ctx, a); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	_, err = m.store.State.ExecContext(ctx, `UPDATE accounts SET ready = (id <> ?1) * ready, main = CASE
		WHEN id = ?1 THEN 0
		WHEN ?2 THEN coalesce(id = (SELECT id FROM accounts WHERE ready = 1 AND id <> ?1 ORDER BY added LIMIT 1), 0)
		ELSE main END`, id, a.Main)
	if err != nil {
		return err
	}
	crashstep.At(crashstep.AccountLeaving)
	m.Changed.Send()
	return m.erase(ctx, a)
}

// erase deletes what is left of an account that isn't ready. The note about it
// goes last, so that the next start can finish the job.
func (m *Manager) erase(ctx context.Context, a Account) error {
	if err := m.forget(ctx, a.ID); err != nil {
		return err
	}
	p, err := m.provider(a.Provider)
	if err != nil {
		return err
	}
	for _, secret := range p.Secrets() {
		if err := m.keyring.Delete(ctx, entry(a.ID, secret)); err != nil {
			return err
		}
	}
	crashstep.At(crashstep.AccountUnlocked)
	_, err = m.store.State.ExecContext(ctx, `DELETE FROM accounts WHERE id = ? AND ready = 0`, a.ID)
	return err
}

// free makes sure that no other account has the same name or address.
func (m *Manager) free(ctx context.Context, self ID, s provider.Settings) error {
	for _, required := range []string{provider.SettingName, provider.SettingAddress} {
		if s[required] == "" {
			return &provider.Failure{Err: provider.ErrSettings, Text: "The account needs an address and a name"}
		}
	}
	list, err := m.List(ctx)
	if err != nil {
		return err
	}
	for _, other := range list {
		if other.ID == self {
			continue
		}
		if strings.EqualFold(other.Address(), s[provider.SettingAddress]) {
			return &provider.Failure{Err: provider.ErrSettings, Text: "Pigeon already has an account with this address"}
		}
		if strings.EqualFold(other.Name(), s[provider.SettingName]) {
			return &provider.Failure{Err: provider.ErrSettings, Text: "Another account already has this name"}
		}
	}
	return nil
}

// takeSecrets moves the secrets out of the settings, so that they are never
// stored with them.
func (m *Manager) takeSecrets(a *Account) (provider.Settings, error) {
	p, err := m.provider(a.Provider)
	if err != nil {
		return nil, err
	}
	a.Settings = maps.Clone(a.Settings)
	secrets := provider.Settings{}
	for _, name := range p.Secrets() {
		if v, ok := a.Settings[name]; ok {
			secrets[name] = v
			delete(a.Settings, name)
		}
	}
	return secrets, nil
}

func (m *Manager) saveSecrets(ctx context.Context, id ID, secrets provider.Settings) error {
	for _, name := range slices.Sorted(maps.Keys(secrets)) {
		label := fmt.Sprintf("Pigeon: %s of account %d", name, id)
		if err := m.keyring.Set(ctx, entry(id, name), label, []byte(secrets[name])); err != nil {
			return err
		}
	}
	return nil
}

// WithSecrets returns an account's settings together with its secrets, for
// signing in.
func (m *Manager) WithSecrets(ctx context.Context, a Account) (provider.Settings, error) {
	p, err := m.provider(a.Provider)
	if err != nil {
		return nil, err
	}
	full := maps.Clone(a.Settings)
	for _, name := range p.Secrets() {
		v, err := m.keyring.Get(ctx, entry(a.ID, name))
		if err != nil {
			return nil, err
		}
		full[name] = string(v)
	}
	return full, nil
}

// Open prepares an account for syncing.
func (m *Manager) Open(ctx context.Context, a Account) (provider.Account, error) {
	p, err := m.provider(a.Provider)
	if err != nil {
		return nil, err
	}
	full, err := m.WithSecrets(ctx, a)
	if err != nil {
		return nil, err
	}
	return p.Open(ctx, full)
}

// entry is the name of a secret in the keyring. It has the account's number, not
// its address.
func entry(id ID, secret string) string { return fmt.Sprintf("account-%d-%s", id, secret) }

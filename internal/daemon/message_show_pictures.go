// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/pictures"
	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/server"
)

const (
	// insideEach is the size up to which a picture inside an email appears by
	// itself, and insideAll how much those of one email may have together.
	insideEach = 1 << 20
	insideAll  = 10 << 20
	// insideMost is the size of a picture inside an email that is shown at all.
	insideMost = 15 << 20
	// loadedAtOnce is how many pictures are fetched from the internet at once.
	loadedAtOnce = 4
)

// senderLearns is what "Show pictures" asks about.
const senderLearns = "Show pictures from the internet? The sender learns that you opened this email, when, and your network address."

// showPicturesRequest loads pictures of a message and saves them anew, for as
// long as its conversation is watched.
func (d *Daemon) showPicturesRequest() server.Request {
	return server.Define("message.show_pictures", server.All, func(ctx context.Context, f protocol.PicturesFields) (any, error) {
		open, err := d.data.get()
		if err != nil {
			return nil, err
		}
		if f.From != protocol.PictureInEmail && f.From != protocol.PictureOnWeb {
			return nil, &protocol.Error{Kind: protocol.BadRequest, Text: `"from" is "email" or "web"`}
		}
		m, err := messageText(ctx, open, f.Message)
		if err != nil {
			return nil, err
		}
		held, err := d.pictures.Of(m.number)
		if err != nil {
			return nil, &protocol.Error{Kind: protocol.Changed, Text: "Open the conversation to see its pictures"}
		}
		ctx, done := held.While(ctx)
		defer done()

		all := picturesOf(m.body.Blocks)
		var wanted []int // by their numbers
		for i, p := range all {
			if pictureSource(p) == f.From && (f.Picture == 0 || f.Picture == i+1) {
				wanted = append(wanted, i+1)
			}
		}
		if f.From == protocol.PictureOnWeb {
			if len(wanted) == 0 {
				return protocol.Pictures{Pictures: []protocol.Picture{}}, nil
			}
			if err := server.Confirm(ctx, senderLearns, "Show pictures"); err != nil {
				return nil, err
			}
			return d.fromWeb(ctx, held, all, wanted), nil
		}
		return d.fromEmail(ctx, open, held, m, all, wanted, f.Picture != 0), nil
	})
}

// picturesOf are the pictures of a text. Their numbers are their places here,
// from 1.
func picturesOf(list []provider.Block) (all []*provider.Picture) {
	for _, b := range list {
		if b.Picture != nil {
			all = append(all, b.Picture)
		}
	}
	return all
}

func pictureSource(p *provider.Picture) string {
	switch {
	case p.Part != "":
		return protocol.PictureInEmail
	case p.URL != "":
		return protocol.PictureOnWeb
	}
	return ""
}

func shown(number int, p pictures.Picture, err error) protocol.Picture {
	if err != nil {
		return protocol.Picture{Picture: number, State: protocol.PictureFailed}
	}
	return protocol.Picture{Picture: number, Path: p.Path, Width: p.Width, Height: p.Height}
}

// fromEmail fetches pictures that are parts of the message, which tells the
// sender nothing. asked says that the user wants this one, however large.
func (d *Daemon) fromEmail(ctx context.Context, open *opened, held *pictures.Held, m message,
	all []*provider.Picture, wanted []int, asked bool) protocol.Pictures {
	sizes := map[string]int64{}
	for _, a := range m.body.Attachments {
		sizes[a.Part] = a.Size
	}
	answer := protocol.Pictures{Pictures: []protocol.Picture{}}
	var used int64
	failed := 0
	for _, n := range wanted {
		part := all[n-1].Part
		large := protocol.Picture{Picture: n, State: protocol.PictureLarge}
		if !asked && !byItself(sizes[part], used) {
			answer.Pictures = append(answer.Pictures, large)
			continue
		}
		if p, ok := held.Saved(n); ok {
			used += sizes[part]
			answer.Pictures = append(answer.Pictures, shown(n, p, nil))
			continue
		}
		data, err := fetchPart(ctx, open, m, part)
		switch {
		case err != nil:
		case !asked && !byItself(int64(len(data)), used):
			answer.Pictures = append(answer.Pictures, large)
			continue
		default:
			used += int64(len(data))
		}
		var p pictures.Picture
		if err == nil {
			p, err = held.Save(n, data)
		}
		if err != nil {
			failed++
		}
		answer.Pictures = append(answer.Pictures, shown(n, p, err))
	}
	if failed > 0 {
		logs.Info("pictures inside an email couldn't be shown", logs.Count("number", failed))
	}
	return answer
}

// byItself says whether a picture inside an email appears without a click, after
// others of the same email with used bytes together.
func byItself(size, used int64) bool { return size <= insideEach && used+size <= insideAll }

func fetchPart(ctx context.Context, open *opened, m message, part string) ([]byte, error) {
	r, err := open.engine.Attachment(ctx, m.account, m.id, part)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, insideMost+1))
	if err == nil && len(data) > insideMost {
		err = errors.New("the picture is too large")
	}
	return data, err
}

// fromWeb loads pictures from the internet, a few at once. An address that is in
// the email twice is loaded once.
func (d *Daemon) fromWeb(ctx context.Context, held *pictures.Held, all []*provider.Picture, wanted []int) protocol.Pictures {
	type loaded struct {
		data []byte
		err  error
	}
	budget := pictures.NewBudget()
	byAddress := map[string]func() loaded{}
	turn := make(chan struct{}, loadedAtOnce)
	answers := make([]protocol.Picture, len(wanted))
	var running sync.WaitGroup
	for i, n := range wanted {
		if p, ok := held.Saved(n); ok {
			answers[i] = shown(n, p, nil)
			continue
		}
		address := all[n-1].URL
		load := byAddress[address]
		if load == nil {
			if len(byAddress) >= pictures.MaxCount {
				answers[i] = protocol.Picture{Picture: n, State: protocol.PictureFailed}
				continue
			}
			load = sync.OnceValue(func() loaded {
				turn <- struct{}{}
				defer func() { <-turn }()
				data, err := d.fetcher.Fetch(ctx, address, budget)
				return loaded{data, err}
			})
			byAddress[address] = load
		}
		running.Add(1)
		logs.Go(func() {
			defer running.Done()
			got := load()
			var p pictures.Picture
			err := got.err
			if err == nil {
				p, err = held.Save(n, got.data)
			}
			answers[i] = shown(n, p, err)
		})
	}
	running.Wait()
	// The errors name addresses, so only their number is logged.
	failed := 0
	for _, a := range answers {
		if a.State == protocol.PictureFailed {
			failed++
		}
	}
	logs.Info("pictures were loaded from the internet", logs.Count("shown", len(answers)-failed), logs.Count("failed", failed))
	return protocol.Pictures{Pictures: answers}
}

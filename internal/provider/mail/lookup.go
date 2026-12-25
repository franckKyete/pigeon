// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"cmp"
	"context"
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	lookUpTime = 8 * time.Second
	// maxPublished is far more than any real answer needs.
	maxPublished = 256 << 10
)

// published is what a mail domain says about its servers, ready to be suggested.
type published struct{ receiving, sending, user string }

// lookUp asks the mail domain itself, never a third party. It prefers
// the DNS entries (RFC 6186) to the autoconfig file.
func lookUp(ctx context.Context, domain, address string) published {
	return finder{net.DefaultResolver.LookupSRV, http.DefaultTransport}.find(ctx, domain, address)
}

type finder struct {
	srv func(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	web http.RoundTripper
}

func (f finder) find(ctx context.Context, domain, address string) published {
	ctx, cancel := context.WithTimeout(ctx, lookUpTime)
	defer cancel()
	// Everything at the same time, because one lost question to DNS already
	// takes most of it.
	file := make(chan published, 1)
	go func() { file <- f.fromFile(ctx, domain, address) }()
	var in, out string
	var dns sync.WaitGroup
	dns.Go(func() { in = f.fromDNS(ctx, receiving, domain, "imaps", "imap") })
	dns.Go(func() { out = f.fromDNS(ctx, sending, domain, "submissions", "submission") })
	dns.Wait()
	if in != "" && out != "" {
		return published{receiving: in, sending: out}
	}
	rest := <-file
	return published{cmp.Or(in, rest.receiving), cmp.Or(out, rest.sending), rest.user}
}

func (f finder) fromFile(ctx context.Context, domain, address string) published {
	return prefer(ctx, func(ctx context.Context) published {
		return f.fileAt(ctx, "https://autoconfig."+domain+"/mail/config-v1.1.xml", address)
	}, func(ctx context.Context) published {
		return f.fileAt(ctx, "https://"+domain+"/.well-known/autoconfig/mail/config-v1.1.xml", address)
	})
}

func (f finder) fileAt(ctx context.Context, url, address string) published {
	file, ok := f.fetch(ctx, url)
	if !ok {
		return published{}
	}
	in, user := file.server(receiving, "imap", file.Incoming, address)
	out, _ := file.server(sending, "smtp", file.Outgoing, address)
	if in == "" && out == "" {
		return published{}
	}
	return published{in, out, user}
}

// fromDNS returns the first server of the encrypted service, or else of the one
// that starts encryption later.
func (f finder) fromDNS(ctx context.Context, p protocol, domain, encrypted, upgrading string) string {
	return prefer(ctx, func(ctx context.Context) string {
		return f.entry(ctx, p, domain, encrypted, false)
	}, func(ctx context.Context) string {
		return f.entry(ctx, p, domain, upgrading, true)
	})
}

// prefer asks both at the same time. It returns the first answer unless that is
// empty, however early the second one arrives.
func prefer[T comparable](ctx context.Context, first, second func(context.Context) T) T {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	other := make(chan T, 1)
	go func() { other <- second(ctx) }()
	var none T
	if answer := first(ctx); answer != none {
		return answer
	}
	return <-other
}

func (f finder) entry(ctx context.Context, p protocol, domain, service string, startTLS bool) string {
	// The final dot keeps the search domains of the local network out.
	_, list, err := f.srv(ctx, service, "tcp", domain+".")
	if err != nil || len(list) == 0 || list[0].Target == "." {
		return "" // "." says that the domain doesn't offer this service
	}
	text := p.format(Server{Host: strings.TrimSuffix(list[0].Target, "."), Port: int(list[0].Port), StartTLS: startTLS})
	if _, err := p.parse(text); err != nil {
		return ""
	}
	return text
}

// autoconfig is the part of the file that matters here.
type autoconfig struct {
	Incoming []autoconfigServer `xml:"emailProvider>incomingServer"`
	Outgoing []autoconfigServer `xml:"emailProvider>outgoingServer"`
}

type autoconfigServer struct {
	Type       string `xml:"type,attr"`
	Hostname   string `xml:"hostname"`
	Port       int    `xml:"port"`
	SocketType string `xml:"socketType"`
	Username   string `xml:"username"`
}

func (f finder) fetch(ctx context.Context, url string) (file autoconfig, ok bool) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return file, false
	}
	client := http.Client{Transport: f.web, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 3 {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	answer, err := client.Do(request)
	if err != nil {
		return file, false
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return file, false
	}
	return file, xml.NewDecoder(io.LimitReader(answer.Body, maxPublished)).Decode(&file) == nil
}

func (autoconfig) server(p protocol, kind string, list []autoconfigServer, address string) (server, user string) {
	local, domain := address[:strings.LastIndexByte(address, '@')], domainOf(address)
	fill := strings.NewReplacer("%EMAILADDRESS%", address, "%EMAILLOCALPART%", local, "%EMAILDOMAIN%", domain).Replace
	for _, s := range list {
		if s.Type != kind || s.SocketType != "SSL" && s.SocketType != "STARTTLS" {
			continue
		}
		text := p.format(Server{Host: strings.ToLower(fill(strings.TrimSpace(s.Hostname))), Port: s.Port, StartTLS: s.SocketType == "STARTTLS"})
		if _, err := p.parse(text); err == nil {
			return text, fill(strings.TrimSpace(s.Username))
		}
	}
	return "", ""
}

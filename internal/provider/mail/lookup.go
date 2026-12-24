// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	lookUpTime = 8 * time.Second
	// maxPublished is far more than any real answer needs.
	maxPublished = 256 << 10
)

// published is what a mail domain says about its servers, ready to be suggested.
type published struct{ receiving, sending, user string }

// lookUp asks the mail domain itself, never a third party: first its DNS
// entries (RFC 6186), then its autoconfig file.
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
	p := published{
		receiving: f.fromDNS(ctx, receiving, domain, "imaps", "imap"),
		sending:   f.fromDNS(ctx, sending, domain, "submissions", "submission"),
	}
	if p.receiving != "" && p.sending != "" {
		return p
	}
	for _, url := range []string{
		"https://autoconfig." + domain + "/mail/config-v1.1.xml",
		"https://" + domain + "/.well-known/autoconfig/mail/config-v1.1.xml",
	} {
		file, ok := f.fetch(ctx, url)
		if !ok {
			continue
		}
		in, user := file.server(receiving, "imap", file.Incoming, address)
		out, _ := file.server(sending, "smtp", file.Outgoing, address)
		if in != "" || out != "" {
			return published{orElse(p.receiving, in), orElse(p.sending, out), user}
		}
	}
	return p
}

// fromDNS returns the first server of the encrypted service, or else of the one
// that starts encryption later.
func (f finder) fromDNS(ctx context.Context, p protocol, domain, encrypted, upgrading string) string {
	for _, service := range []string{encrypted, upgrading} {
		_, list, err := f.srv(ctx, service, "tcp", domain)
		if err != nil || len(list) == 0 || list[0].Target == "." {
			continue // "." says that the domain doesn't offer this service
		}
		s := Server{Host: strings.TrimSuffix(list[0].Target, "."), Port: int(list[0].Port), StartTLS: service == upgrading}
		if _, err := p.parse(p.format(s)); err == nil {
			return p.format(s)
		}
	}
	return ""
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

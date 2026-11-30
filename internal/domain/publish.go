package domain

import (
	"context"

	"github.com/shahriyardx/mails/internal/httpx"
)

// PublishStep is what publishing did with one record.
type PublishStep struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Purpose string `json:"purpose"`
	// Action: created, updated, unchanged, kept (left as the owner set it),
	// or skipped (see Note).
	Action string `json:"action"`
	Note   string `json:"note,omitempty"`
}

// DNSPublisher writes records at the domain's DNS host (Cloudflare).
type DNSPublisher interface {
	PublishDNS(ctx context.Context, domain string, records []Record) ([]PublishStep, error)
}

// PublishDNS writes the domain's records through the Publisher, then checks
// the domain again so the page shows what took. Informational records (a
// DKIM key set up elsewhere) are reported as skipped: there is nothing to
// write for them.
func (s *Service) PublishDNS(ctx context.Context, idOrName string) (*Domain, []PublishStep, error) {
	if s.Publisher == nil {
		return nil, nil, httpx.Invalid("", "Connect Cloudflare first (Settings -> Cloudflare)")
	}
	d, err := s.Get(ctx, idOrName)
	if err != nil {
		return nil, nil, err
	}
	if d.InheritedFrom != nil {
		return nil, nil, httpx.Invalid("", "This domain uses its parent's records")
	}
	var write []Record
	var steps []PublishStep
	for _, r := range Records(d) {
		if r.Informational {
			steps = append(steps, PublishStep{Kind: r.Kind, Name: r.Name, Purpose: r.Purpose, Action: "skipped",
				Note: "The key was set up elsewhere; generate a new one to publish it"})
			continue
		}
		write = append(write, r)
	}
	done, err := s.Publisher.PublishDNS(ctx, d.Name, write)
	if err != nil {
		return nil, nil, err
	}
	steps = append(steps, done...)
	// The records only just went in: SES may need a while, but the SPF and
	// DMARC ticks come from our own lookup and show at once.
	d, err = s.Refresh(ctx, d.ID)
	if err != nil {
		return nil, nil, err
	}
	return d, steps, nil
}

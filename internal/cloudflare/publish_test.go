package cloudflare_test

import (
	"context"
	"testing"

	"github.com/shahriyardx/mails/internal/cloudflare"
	"github.com/shahriyardx/mails/internal/domain"
)

// The records Mails asks for on a.test, as domain.Records builds them.
var wanted = []domain.Record{
	{Kind: "TXT", Name: "mails._domainkey.a.test", Value: "p=NEWKEY", Purpose: "DKIM signing"},
	{Kind: "MX", Name: "mail.a.test", Value: "feedback-smtp.us-east-1.amazonses.com", Priority: 10, Purpose: "Bounce return path"},
	{Kind: "TXT", Name: "mail.a.test", Value: "v=spf1 include:amazonses.com ~all", Purpose: "SPF for return path"},
	{Kind: "TXT", Name: "a.test", Value: "v=spf1 include:amazonses.com include:_spf.mx.cloudflare.net ~all", Purpose: "SPF"},
	{Kind: "TXT", Name: "_dmarc.a.test", Value: "v=DMARC1; p=none; rua=mailto:dmarc@a.test", Purpose: "DMARC policy"},
}

func record(f []cloudflare.DNSRecord, typ, name string) []cloudflare.DNSRecord {
	var out []cloudflare.DNSRecord
	for _, r := range f {
		if r.Type == typ && r.Name == name {
			out = append(out, r)
		}
	}
	return out
}

func TestPublishDNS(t *testing.T) {
	s, fake := setup(t)
	ctx := context.Background()
	if _, err := s.Connect(ctx, "tok-0001"); err != nil {
		t.Fatal(err)
	}
	// What the owner already has: a stricter SPF with Google in it, their own
	// DMARC policy, and an old DKIM key at the same selector.
	fake.DNS = []cloudflare.DNSRecord{
		{ID: "own_spf", Type: "TXT", Name: "a.test", Content: "v=spf1 include:_spf.google.com -all"},
		{ID: "own_dmarc", Type: "TXT", Name: "_dmarc.a.test", Content: "v=DMARC1; p=quarantine"},
		{ID: "old_dkim", Type: "TXT", Name: "mails._domainkey.a.test", Content: "p=OLDKEY"},
	}

	steps, err := s.PublishDNS(ctx, "a.test", wanted)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"updated", "created", "created", "updated", "kept"}
	for i, st := range steps {
		if st.Action != want[i] {
			t.Errorf("%s %s: %s (%s), want %s", st.Kind, st.Name, st.Action, st.Note, want[i])
		}
	}

	spf := record(fake.DNS, "TXT", "a.test")
	if len(spf) != 1 || spf[0].Content != "v=spf1 include:_spf.google.com include:amazonses.com include:_spf.mx.cloudflare.net -all" {
		t.Errorf("SPF = %+v: one record, includes added, -all kept", spf)
	}
	if d := record(fake.DNS, "TXT", "_dmarc.a.test"); len(d) != 1 || d[0].Content != "v=DMARC1; p=quarantine" {
		t.Errorf("DMARC = %+v: the owner's policy must stay", d)
	}
	if k := record(fake.DNS, "TXT", "mails._domainkey.a.test"); len(k) != 1 || k[0].Content != "p=NEWKEY" {
		t.Errorf("DKIM = %+v", k)
	}
	if mx := record(fake.DNS, "MX", "mail.a.test"); len(mx) != 1 || mx[0].Priority != 10 {
		t.Errorf("MX = %+v", mx)
	}

	// Again: nothing left to do.
	steps, err = s.PublishDNS(ctx, "a.test", wanted)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range steps {
		if st.Action != "unchanged" && st.Action != "kept" {
			t.Errorf("second run: %s %s %s", st.Kind, st.Name, st.Action)
		}
	}
}

func TestPublishDNSNeverReplacesWithCNAME(t *testing.T) {
	s, fake := setup(t)
	ctx := context.Background()
	if _, err := s.Connect(ctx, "tok-0001"); err != nil {
		t.Fatal(err)
	}
	fake.DNS = []cloudflare.DNSRecord{{ID: "x", Type: "TXT", Name: "k1._domainkey.a.test", Content: "p=SOMETHING"}}
	steps, err := s.PublishDNS(ctx, "a.test", []domain.Record{
		{Kind: "CNAME", Name: "k1._domainkey.a.test", Value: "k1.dkim.amazonses.com"},
		{Kind: "CNAME", Name: "k2._domainkey.a.test", Value: "k2.dkim.amazonses.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if steps[0].Action != "skipped" || steps[1].Action != "created" {
		t.Fatalf("steps = %+v", steps)
	}
	if got := record(fake.DNS, "TXT", "k1._domainkey.a.test"); len(got) != 1 {
		t.Error("the TXT that was there must stay")
	}
}

func TestPublishDNSOutsideTheAccount(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	if _, err := s.Connect(ctx, "tok-0001"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishDNS(ctx, "elsewhere.test", wanted); code(err) != 422 {
		t.Fatalf("err = %v, want 422", err)
	}
	// A subdomain lands in its parent zone.
	if _, err := s.PublishDNS(ctx, "news.a.test", nil); err != nil {
		t.Fatalf("subdomain: %v", err)
	}
}

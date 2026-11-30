package cloudflare

import (
	"context"
	"strings"

	"github.com/shahriyardx/mails/internal/domain"
	"github.com/shahriyardx/mails/internal/httpx"
)

const publishComment = "Added by Mails"

// PublishDNS writes a sending domain's records into its Cloudflare zone
// (domain.DNSPublisher). It changes only what Mails owns and never takes
// away a choice the owner made:
//
//   - DKIM (CNAME or TXT at <selector>._domainkey) and the MAIL FROM MX are
//     created or corrected.
//   - SPF: one record per name is allowed, so an existing one gets the
//     missing includes added in front of its "all", which stays as it was
//     (-all or ~all). Other includes stay too.
//   - DMARC is only created when there is none: an existing policy (say
//     p=quarantine) is the owner's.
//   - A CNAME is never written over other records at the same name.
func (s *Service) PublishDNS(ctx context.Context, name string, records []domain.Record) ([]domain.PublishStep, error) {
	api, _, err := s.Client(ctx)
	if err != nil {
		return nil, err
	}
	zones, err := api.Zones(ctx)
	if err != nil {
		return nil, explain(err, "Zone -> Read")
	}
	zone := zoneFor(zones, name)
	if zone == nil {
		return nil, httpx.Invalid("", name+" is not a zone this Cloudflare token can see. Add the zone to the token, or add the records by hand.")
	}
	steps := make([]domain.PublishStep, 0, len(records))
	for _, r := range records {
		step := domain.PublishStep{Kind: r.Kind, Name: r.Name, Purpose: r.Purpose}
		step.Action, step.Note, err = publishOne(ctx, api, zone.ID, r)
		if err != nil {
			return steps, explain(err, "DNS -> Edit on "+zone.Name)
		}
		steps = append(steps, step)
	}
	return steps, nil
}

// zoneFor is the most specific zone that holds name.
func zoneFor(zones []Zone, name string) *Zone {
	var best *Zone
	for i, z := range zones {
		if (name == z.Name || strings.HasSuffix(name, "."+z.Name)) && (best == nil || len(z.Name) > len(best.Name)) {
			best = &zones[i]
		}
	}
	return best
}

func publishOne(ctx context.Context, api API, zone string, r domain.Record) (action, note string, err error) {
	existing, err := api.DNSRecords(ctx, zone, r.Name)
	if err != nil {
		return "", "", err
	}
	put := func(rec domain.Record, id string) error {
		return api.PutDNSRecord(ctx, zone, DNSRecord{ID: id, Type: rec.Kind, Name: rec.Name, Content: rec.Value, Priority: rec.Priority}, publishComment)
	}
	switch {
	case r.Kind == "CNAME":
		for _, e := range existing {
			if e.Type == "CNAME" {
				if sameHost(e.Content, r.Value) {
					return "unchanged", "", nil
				}
				return "updated", "", put(r, e.ID)
			}
		}
		if len(existing) > 0 {
			return "skipped", "Other records use this name; a CNAME cannot sit beside them", nil
		}
		return "created", "", put(r, "")

	case r.Kind == "MX":
		for _, e := range existing {
			if e.Type == "MX" {
				if sameHost(e.Content, r.Value) && e.Priority == r.Priority {
					return "unchanged", "", nil
				}
				return "updated", "", put(r, e.ID)
			}
		}
		return "created", "", put(r, "")

	case r.Kind == "TXT" && strings.HasPrefix(r.Value, "v=spf1"):
		for _, e := range existing {
			if e.Type == "TXT" && strings.HasPrefix(strings.ToLower(e.Content), "v=spf1") {
				merged, changed := mergeSPF(e.Content, r.Value)
				if !changed {
					return "unchanged", "", nil
				}
				r.Value = merged
				return "updated", "Added " + strings.Join(missingIncludes(e.Content, merged), ", ") + "; the rest is as you had it", put(r, e.ID)
			}
		}
		return "created", "", put(r, "")

	case r.Kind == "TXT" && strings.HasPrefix(r.Value, "v=DMARC1"):
		for _, e := range existing {
			if e.Type == "TXT" && strings.HasPrefix(strings.ToUpper(e.Content), "V=DMARC1") {
				return "kept", "Your DMARC policy stays as it is", nil
			}
		}
		return "created", "", put(r, "")

	default: // DKIM key as TXT
		for _, e := range existing {
			if e.Type == "TXT" {
				if strings.TrimSpace(e.Content) == r.Value {
					return "unchanged", "", nil
				}
				return "updated", "", put(r, e.ID)
			}
		}
		for _, e := range existing {
			if e.Type == "CNAME" {
				return "skipped", "A CNAME uses this name; remove it to publish the key", nil
			}
		}
		return "created", "", put(r, "")
	}
}

func sameHost(a, b string) bool {
	return strings.EqualFold(strings.TrimSuffix(a, "."), strings.TrimSuffix(b, "."))
}

// mergeSPF adds want's include: mechanisms that have is missing, just
// before its "all" (any qualifier) or at the end. Everything else in have
// is kept as written.
func mergeSPF(have, want string) (string, bool) {
	terms := strings.Fields(have)
	present := map[string]bool{}
	for _, t := range terms {
		present[strings.ToLower(t)] = true
	}
	var add []string
	for _, t := range strings.Fields(want) {
		if strings.HasPrefix(strings.ToLower(t), "include:") && !present[strings.ToLower(t)] {
			add = append(add, t)
		}
	}
	if len(add) == 0 {
		return have, false
	}
	at := len(terms)
	for i, t := range terms {
		if strings.TrimLeft(strings.ToLower(t), "+-~?") == "all" {
			at = i
			break
		}
	}
	out := append(append(append([]string{}, terms[:at]...), add...), terms[at:]...)
	return strings.Join(out, " "), true
}

func missingIncludes(before, after string) []string {
	had := map[string]bool{}
	for _, t := range strings.Fields(before) {
		had[strings.ToLower(t)] = true
	}
	var out []string
	for _, t := range strings.Fields(after) {
		if !had[strings.ToLower(t)] {
			out = append(out, t)
		}
	}
	return out
}

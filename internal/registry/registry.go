// Package registry reads the public Terraform Registry. It sends nothing about the
// user or the module: only the provider being looked up appears in the URL.
package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/go-version"
	"github.com/marques-technologies/terraplus/internal/exit"
)

// Client reads a registry.
type Client struct {
	Base string // without a trailing slash
	HTTP *http.Client
}

// Default is the public registry.
func Default() *Client {
	return &Client{Base: "https://registry.terraform.io", HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// Provider is a provider in the registry.
type Provider struct {
	Source    string // namespace/name
	Tier      string // official or partner
	downloads int
}

// Providers lists the official and partner providers, most downloaded first.
// Community providers are not listed, but Versions finds them by name.
func (c *Client) Providers(ctx context.Context) ([]Provider, error) {
	tiers := []string{"official", "partner"}
	lists := make([][]Provider, len(tiers))
	errs := make([]error, len(tiers))
	var wg sync.WaitGroup
	for i, tier := range tiers {
		wg.Go(func() { lists[i], errs[i] = c.tier(ctx, tier) })
	}
	wg.Wait()
	var out []Provider
	for i := range tiers {
		if errs[i] != nil {
			return nil, errs[i]
		}
		out = append(out, lists[i]...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].downloads > out[j].downloads })
	return out, nil
}

func (c *Client) tier(ctx context.Context, tier string) ([]Provider, error) {
	var out []Provider
	for page := 1; page > 0 && page <= 20; {
		var doc struct {
			Data []struct {
				Attributes struct {
					FullName  string `json:"full-name"`
					Tier      string `json:"tier"`
					Downloads int    `json:"downloads"`
					Unlisted  bool   `json:"unlisted"`
				} `json:"attributes"`
			} `json:"data"`
			Meta struct {
				Pagination struct {
					Next int `json:"next-page"`
				} `json:"pagination"`
			} `json:"meta"`
		}
		q := url.Values{"filter[tier]": {tier}, "page[size]": {"100"}, "page[number]": {fmt.Sprint(page)}}
		if err := c.get(ctx, "/v2/providers?"+q.Encode(), &doc); err != nil {
			return nil, err
		}
		for _, d := range doc.Data {
			if a := d.Attributes; !a.Unlisted && CheckSource(a.FullName) == nil {
				out = append(out, Provider{a.FullName, a.Tier, a.Downloads})
			}
		}
		page = doc.Meta.Pagination.Next
	}
	return out, nil
}

// Versions lists the stable versions of a provider, newest first.
func (c *Client) Versions(ctx context.Context, source string) ([]string, error) {
	if err := CheckSource(source); err != nil {
		return nil, err
	}
	var doc struct {
		Versions []struct {
			Version string `json:"version"`
		} `json:"versions"`
	}
	if err := c.get(ctx, "/v1/providers/"+source+"/versions", &doc); err != nil {
		return nil, err
	}
	var parsed version.Collection
	for _, v := range doc.Versions {
		if p, err := version.NewSemver(v.Version); err == nil && p.Prerelease() == "" {
			parsed = append(parsed, p)
		}
	}
	if len(parsed) == 0 {
		return nil, exit.Failuref("the Registry lists no stable version of %s", source)
	}
	sort.Sort(sort.Reverse(parsed))
	out := make([]string, len(parsed))
	for i, v := range parsed {
		out[i] = v.String()
	}
	return out, nil
}

func (c *Client) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+path, nil)
	if err != nil {
		return exit.Failuref("could not query the Registry: %v", err)
	}
	req.Header.Set("User-Agent", "terraplus")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return exit.Failuref("could not reach the Registry: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return exit.Usagef("the Registry does not have this provider. Check the namespace and name")
	}
	if resp.StatusCode != http.StatusOK {
		return exit.Failuref("the Registry answered %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(into); err != nil {
		return exit.Failuref("could not read the Registry's answer: %v", err)
	}
	return nil
}

// CheckSource validates a namespace/name address.
func CheckSource(s string) error {
	parts := strings.Split(s, "/")
	ok := len(parts) == 2
	for _, p := range parts {
		ok = ok && p != "" && !strings.HasPrefix(p, "-") && strings.Trim(p, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") == ""
	}
	if !ok {
		return exit.Usagef("invalid provider %q: use namespace/name, such as hashicorp/aws", s)
	}
	return nil
}

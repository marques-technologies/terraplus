package registry_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/marques-technologies/terraplus/internal/exit"
	"github.com/marques-technologies/terraplus/internal/registry"
)

func client(t *testing.T, h http.HandlerFunc) *registry.Client {
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return &registry.Client{Base: s.URL, HTTP: s.Client()}
}

func TestProviders(t *testing.T) {
	c := client(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		item := `{"attributes":{"full-name":%q,"tier":%q,"downloads":%d}}`
		switch q.Get("filter[tier]") + q.Get("page[number]") {
		case "official1":
			fmt.Fprintf(w, `{"data":[`+item+`],"meta":{"pagination":{"next-page":null}}}`, "hashicorp/aws", "official", 10)
		case "partner1":
			fmt.Fprintf(w, `{"data":[`+item+`],"meta":{"pagination":{"next-page":2}}}`, "a/small", "partner", 1)
		case "partner2":
			fmt.Fprintf(w, `{"data":[`+item+`,`+item+`],"meta":{"pagination":{"next-page":null}}}`, "b/big", "partner", 99, "../evil", "partner", 100)
		}
	})
	list, err := c.Providers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range list {
		got = append(got, p.Source)
	}
	if strings.Join(got, ",") != "b/big,hashicorp/aws,a/small" {
		t.Errorf("providers = %v", got)
	}
}

func TestVersions(t *testing.T) {
	c := client(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/providers/a/b/versions":
			fmt.Fprint(w, `{"versions":[{"version":"1.9.0"},{"version":"1.10.0"},{"version":"2.0.0-beta1"},{"version":"junk"}]}`)
		case "/v1/providers/a/down/versions":
			http.Error(w, "", http.StatusBadGateway)
		default:
			http.NotFound(w, r)
		}
	})
	got, err := c.Versions(context.Background(), "a/b")
	if err != nil || strings.Join(got, ",") != "1.10.0,1.9.0" {
		t.Errorf("versions = %v, %v", got, err)
	}
	for source, code := range map[string]int{"a/nope": exit.Usage, "a/down": exit.Failure, "../x": exit.Usage, "a/b?c": exit.Usage} {
		if _, err := c.Versions(context.Background(), source); exit.Code(err) != code {
			t.Errorf("%s: %v", source, err)
		}
	}
}

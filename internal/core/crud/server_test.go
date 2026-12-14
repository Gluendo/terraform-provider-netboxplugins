package crud

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Gluendo/terraform-provider-netboxplugins/internal/core/client"
	"github.com/Gluendo/terraform-provider-netboxplugins/internal/core/detect"
	"github.com/Gluendo/terraform-provider-netboxplugins/internal/core/model"
)

var examplePlugin = &model.Plugin{
	Name: "example", Title: "NetBox Example", Package: "netbox-plugin-example", StatusKey: "netbox_example",
	Compatibility: []model.Compatibility{{NetBox: ">= 4.7.0, < 4.8.0", Plugin: ">= 2.0.0, < 3.0.0"}},
}

func TestCheckPluginMissing(t *testing.T) {
	srv := &ServerData{Info: detect.Info{NetBoxVersion: "4.7.5", Plugins: map[string]string{"netbox_other": "1.0"}}}
	diags := srv.CheckPlugin(examplePlugin)
	if !diags.HasError() {
		t.Fatal("expected an error for a missing plugin")
	}
	got := diags.Errors()[0]
	if !strings.Contains(got.Summary(), "netbox-plugin-example") || !strings.Contains(got.Detail(), "netbox_other 1.0") {
		t.Fatalf("error does not name the plugin and the installed ones: %s / %s", got.Summary(), got.Detail())
	}
}

func TestCheckPluginUntestedWarnsOnce(t *testing.T) {
	srv := &ServerData{Info: detect.Info{NetBoxVersion: "4.7.5", Plugins: map[string]string{"netbox_example": "3.1.0"}}}
	first := srv.CheckPlugin(examplePlugin)
	if first.HasError() || first.WarningsCount() != 1 {
		t.Fatalf("first check: want one warning, got %v", first)
	}
	if again := srv.CheckPlugin(examplePlugin); again.WarningsCount() != 0 {
		t.Fatalf("second check: want no repeated warning, got %v", again)
	}
}

func TestCheckPluginSkipVersionCheck(t *testing.T) {
	srv := &ServerData{SkipVersionCheck: true, Info: detect.Info{NetBoxVersion: "4.7.5", Plugins: map[string]string{"netbox_example": "3.1.0"}}}
	if d := srv.CheckPlugin(examplePlugin); len(d) != 0 {
		t.Fatalf("want no diagnostics, got %v", d)
	}
}

func TestCheckPluginSupported(t *testing.T) {
	srv := &ServerData{Info: detect.Info{NetBoxVersion: "4.7.5", Plugins: map[string]string{"netbox_example": "2.4.1"}}}
	if d := srv.CheckPlugin(examplePlugin); len(d) != 0 {
		t.Fatalf("want no diagnostics, got %v", d)
	}
}

// A custom field created after the first read of the definitions, as in an
// apply that creates the field and an object using it, is found by reading
// the definitions again.
func TestCustomFieldTypesRefreshOnUnknownName(t *testing.T) {
	var reads atomic.Int32
	defined := []string{`{"name":"site_code","type":{"value":"text","label":"Text"}}`}
	nb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/extras/custom-fields/" {
			http.NotFound(w, r)
			return
		}
		reads.Add(1)
		fmt.Fprintf(w, `{"count":%d,"next":null,"results":[%s]}`, len(defined), strings.Join(defined, ","))
	}))
	defer nb.Close()
	c, err := client.New(client.Config{ServerURL: nb.URL, APIToken: "test"})
	if err != nil {
		t.Fatal(err)
	}
	srv := &ServerData{Client: c}
	ctx := context.Background()

	if _, err := srv.CustomFieldTypes(ctx, []string{"site_code"}); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.CustomFieldTypes(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if n := reads.Load(); n != 1 {
		t.Fatalf("known names: want 1 read of the definitions, got %d", n)
	}

	defined = append(defined, `{"name":"cost","type":{"value":"integer","label":"Integer"}}`)
	got, err := srv.CustomFieldTypes(ctx, []string{"site_code", "cost"})
	if err != nil {
		t.Fatal(err)
	}
	if got["cost"] != "integer" || reads.Load() != 2 {
		t.Fatalf("unknown name: want cost=integer after a second read, got %v after %d reads", got, reads.Load())
	}
}

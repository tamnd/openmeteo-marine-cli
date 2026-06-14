package marine

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring (mint, body, resolve), which need no network. The client's
// HTTP behaviour is covered in marine_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "marine" {
		t.Errorf("Scheme = %q, want marine", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "marine" {
		t.Errorf("Identity.Binary = %q, want marine", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in  string
		typ string
		id  string
	}{
		{"48.8566,2.3522", "point", "48.8566,2.3522"},
		{"51.5074,-0.1278", "point", "51.5074,-0.1278"},
		{"35.6762,139.6503", "point", "35.6762,139.6503"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil {
			t.Errorf("Classify(%q) error: %v", tc.in, err)
			continue
		}
		if typ != tc.typ {
			t.Errorf("Classify(%q) type = %q, want %q", tc.in, typ, tc.typ)
		}
		if id != tc.id {
			t.Errorf("Classify(%q) id = %q, want %q", tc.in, id, tc.id)
		}
	}
}

func TestClassifyError(t *testing.T) {
	_, _, err := Domain{}.Classify("not-a-coord")
	if err == nil {
		t.Error("Classify(\"not-a-coord\") expected error, got nil")
	}
	_, _, err = Domain{}.Classify("")
	if err == nil {
		t.Error("Classify(\"\") expected error, got nil")
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("point", "48.8566,2.3522")
	if err != nil {
		t.Fatalf("Locate error: %v", err)
	}
	want := "https://marine-api.open-meteo.com/v1/marine?latitude=48.8566&longitude=2.3522&current=wave_height"
	if got != want {
		t.Errorf("Locate = %q, want %q", got, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "48.8566,2.3522")
	if err == nil {
		t.Error("Locate with unknown type expected error, got nil")
	}
}

// TestHostWiring mounts the driver in a kit Host and checks the round trip.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	got, err := h.ResolveOn("marine", "48.8566,2.3522")
	if err != nil {
		t.Fatalf("ResolveOn: %v", err)
	}
	// kit URL-encodes the comma in the path segment; both forms are valid.
	s := got.String()
	if s != "marine://point/48.8566,2.3522" && s != "marine://point/48.8566%2C2.3522" {
		t.Errorf("ResolveOn = %q, want marine://point/48.8566,2.3522 or encoded form", s)
	}
}

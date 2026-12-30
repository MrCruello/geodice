package app

import (
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/MrCruello/geodice/internal/codec"
	"github.com/MrCruello/geodice/internal/crypt"
	"github.com/MrCruello/geodice/internal/grid"
)

var update = flag.Bool("update", false, "rewrite testdata/vectors.json")

// Vector fixes the word format. The file is also checked by the WebAssembly
// build and by the Windows build.
type Vector struct {
	Lat, Lon float64
	Cell     uint64
	Password string `json:",omitempty"`
	Salt     uint16 `json:",omitempty"`
	Words    string
}

func TestVectors(t *testing.T) {
	const file = "testdata/vectors.json"
	points := []struct {
		lat, lon float64
		password string
		salt     uint16
	}{
		{48.8583701, 2.2944813, "", 0}, {0, 0, "", 0}, {90, 0, "", 0}, {-90, 0, "", 0}, {-33.8567844, 151.2152967, "", 0},
		{40.6892494, -74.0445004, "", 0}, {-54.8019, -68.303, "", 0}, {78.2232, 15.6267, "", 0}, {12.3456789, 180, "", 0},
		{48.8583701, 2.2944813, "correct horse battery staple", 1}, {48.8583701, 2.2944813, "correct horse battery staple", 32767},
		{-33.8567844, 151.2152967, "pässwörd ✓", 12345}, {90, 0, "x", 0},
	}
	var got []Vector
	for _, p := range points {
		v := Vector{Lat: p.lat, Lon: p.lon, Cell: grid.Encode(p.lat, p.lon), Password: p.password, Salt: p.salt}
		pl := codec.Payload{Cell: v.Cell}
		if p.password != "" {
			e, err := crypt.Encrypt(v.Cell, p.password, p.salt)
			if err != nil {
				t.Fatal(err)
			}
			pl = codec.Payload{Protected: true, Salt: p.salt, Cell: e}
		}
		w, err := codec.Encode(pl)
		if err != nil {
			t.Fatal(err)
		}
		v.Words = codec.Format(w)
		got = append(got, v)
	}
	if *update {
		b, _ := json.MarshalIndent(got, "", "  ")
		os.MkdirAll("testdata", 0o755)
		if err := os.WriteFile(file, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var want []Vector
	if err := json.Unmarshal(raw, &want); err != nil || len(want) != len(got) {
		t.Fatal(err, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("the word format has changed:\n got %+v\nwant %+v", got[i], want[i])
		}
		r, err := Decode(want[i].Words, want[i].Password)
		if err != nil || grid.Encode(r.Place.Lat, r.Place.Lon) != want[i].Cell {
			t.Errorf("%+v decodes to %+v (%v)", want[i], r, err)
		}
	}
}

func TestProtected(t *testing.T) {
	e, err := Encode("48.8583701, 2.2944813", "", "secret")
	if err != nil || !e.Protected {
		t.Fatal(e, err)
	}
	if c := Check(e.Words); !c.OK || !c.Protected {
		t.Error("the check must work without the password")
	}
	if _, err := Decode(e.Words, ""); err != ErrPasswordNeeded {
		t.Error(err)
	}
	d, err := Decode(strings.ToUpper(e.Words), "secret")
	if err != nil || d.Place.Lat != e.Place.Lat || d.Place.Lon != e.Place.Lon {
		t.Error(d, err)
	}
	w, err := Decode(e.Words, "Secret")
	if err != nil || w.Place.Lat == e.Place.Lat || len(w.Warnings) != 1 || w.Warnings[0] != d.Warnings[0] {
		t.Error("a wrong password must look exactly like a right one", w, err)
	}
}

func TestCall(t *testing.T) {
	out := Call("encode", `{"input":"31U DQ 48250 11951"}`)
	if !strings.Contains(out, `"detected":"MGRS / USNG"`) {
		t.Error(out)
	}
	if out := Call("decode", `{"words":"abacus abacus"}`); !strings.Contains(out, `"problem"`) {
		t.Error(out)
	}
	for _, c := range [][2]string{{"encode", `{"input":"nowhere"}`}, {"encode", `[]`}, {"nope", `{}`}} {
		if out := Call(c[0], c[1]); !strings.HasPrefix(out, `{"error":{"message":`) {
			t.Error(out)
		}
	}
	if out := Call("encode", `{"input":"48.9, 2.3"}`); !strings.Contains(out, "only precise to about") {
		t.Error(out)
	}
	if out := Call("passphrase", `{}`); strings.Count(out, "-") < 4 {
		t.Error(out)
	}
}

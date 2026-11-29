package model

import (
	"bytes"
	"reflect"
	"testing"
)

// FuzzDecodeArea gives the reader anything: it must never panic, and whatever it takes the
// writer writes in the one form of record - which reads back as the same area and is written
// the same again.
func FuzzDecodeArea(f *testing.F) {
	f.Add(read(f, "haus.yaml"))
	f.Add(read(f, "haus-before-controls.yaml"))
	f.Add([]byte("name: Garage\n"))
	f.Add([]byte("name: a\nrpc_may_disarm: true\nprograms_may_bypass: true\ncontrols:\n  - datapoint: A/k:1/PRESS_SHORT\n    name: \"- k\"\n    action: arm_perimeter\n"))
	f.Add([]byte("name: a\nsensors:\n  - datapoint: A/b:1/C\n    kind: panic\n    silent: true\n    active:\n      - \"- x\"\n      - 2\n"))
	f.Add([]byte("name: a\noutputs:\n  - channel: A/b:1\n    type: light\n    on:\n      - hazard\n    values:\n      A: \"no\"\n"))
	f.Add([]byte("name: &a b\n"))
	f.Add([]byte("{"))
	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := DecodeArea("f", "k", data)
		if err != nil {
			if a != nil {
				t.Fatal("an error and an area")
			}
			return
		}
		out := EncodeArea(a)
		b, err := DecodeArea("f", "k", out)
		if err != nil {
			t.Fatalf("the writer's file is refused: %v\n%s", err, out)
		}
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("the round trip differs:\n%+v\n%+v\n%s", a, b, out)
		}
		if again := EncodeArea(b); !bytes.Equal(out, again) {
			t.Fatalf("the writer is not stable:\n%s\n%s", out, again)
		}
		// the writer says the names of today, whatever the file said
		if bytes.Contains(out, []byte("\nrpc_may_disarm:")) || bytes.Contains(out, []byte("\nprograms_may_bypass:")) {
			t.Fatalf("the writer says a former name:\n%s", out)
		}
		if err := b.Check(); err != nil {
			t.Fatalf("an area that was read does not pass Check: %v", err)
		}
	})
}

func FuzzParseDuration(f *testing.F) {
	for _, s := range []string{"30s", "1h30min", "", "5", "1min1h", "99999999999999999999s"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d, err := ParseDuration(s)
		if err != nil {
			return
		}
		if d < 0 {
			t.Fatalf("%q is negative: %v", s, d)
		}
		again, err := ParseDuration(d.String())
		if err != nil || again != d {
			t.Fatalf("%q: %v writes %q, which reads %v (%v)", s, int64(d), d.String(), again, err)
		}
	})
}

func FuzzParseRef(f *testing.F) {
	for _, s := range []string{"HmIP-RF/000A:1/STATE", "", "a/b/c", "a/b:1/c/d"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, err := ParseRef(s)
		if err != nil {
			return
		}
		if r.String() != s || ParseChannel(r.Channel()) != nil || r.Device() == "" || InterfaceOf(r.Channel()) != r.Interface {
			t.Fatalf("%q reads as %+v", s, r)
		}
	})
}

// An entry of a webhook sensor's address list: what is read is a range in its one written form,
// it holds the address it was written with, and an address never panics the reader.
func FuzzParseAllow(f *testing.F) {
	for _, s := range []string{"192.168.1.20", "192.168.1.0/24", "fd00::/8", "::ffff:1.2.3.4", "::ffff:1.2.3.0/120", "fe80::1%eth0", "10.0.0.1/8", "", "x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		p, err := ParseAllow(s)
		if err != nil {
			return
		}
		if !p.IsValid() || p != p.Masked() || p.Addr().Is4In6() || p.Addr().Zone() != "" {
			t.Fatalf("%q read as %v", s, p)
		}
		again, err := ParseAllow(p.String())
		if err != nil || again != p {
			t.Fatalf("%q read as %v, which reads as %v %v", s, p, again, err)
		}
		sn := Sensor{Allow: []string{s}}
		if !sn.Allows(p.Addr()) {
			t.Fatalf("%q does not hold its own address %v", s, p.Addr())
		}
	})
}

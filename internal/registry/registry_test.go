package registry

import (
	"errors"
	"strings"
	"testing"
)

func TestRegistry(t *testing.T) {
	r := New[int]("checker")
	r.Register("b", 2)
	r.Register("a", 1)
	if v, err := r.Lookup("a"); err != nil || v != 1 {
		t.Fatalf("Lookup(a) = %v, %v", v, err)
	}
	if got := strings.Join(r.Names(), ","); got != "a,b" {
		t.Fatalf("Names = %s", got)
	}
	_, err := r.Lookup("zz")
	var ue *UnknownError
	if !errors.As(err, &ue) || ue.Name != "zz" || len(ue.Available) != 2 {
		t.Fatalf("unknown lookup: %v", err)
	}
	if !strings.Contains(err.Error(), `unknown checker "zz" (available: a, b)`) {
		t.Fatalf("message: %v", err)
	}
}

func TestRegisterRejectsDuplicatesAndEmpty(t *testing.T) {
	for _, name := range []string{"x", ""} {
		r := New[int]("checker")
		if name != "" {
			r.Register(name, 1)
		}
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("Register(%q) should panic", name)
				}
			}()
			r.Register(name, 2)
		}()
	}
}

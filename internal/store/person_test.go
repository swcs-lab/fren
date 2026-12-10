package store

import (
	"errors"
	"github.com/google/uuid"
	"testing"
)

func TestRenamePerson(t *testing.T) {
	st := openTest(t)
	id, err := st.CreatePerson("alice", "", [][]byte{enc(t, 1)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePerson("bob", "", [][]byte{enc(t, 2)}); err != nil {
		t.Fatal(err)
	}
	if err := st.RenamePerson(id, "alice-baru"); err != nil {
		t.Fatal(err)
	}
	if p, err := st.GetPerson(id); err != nil || p.Name != "alice-baru" {
		t.Fatalf("person = %+v, %v", p, err)
	}
	if err := st.RenamePerson(id, "BOB"); err == nil {
		t.Fatal("rename ke nama person lain harus gagal (UNIQUE)")
	}
	if err := st.RenamePerson(uuid.NewString(), "siapa"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename id tak dikenal = %v", err)
	}
}

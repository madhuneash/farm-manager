package farm

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func jpeg(n int) string {
	b := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, n)...)
	return base64.StdEncoding.EncodeToString(b)
}

func TestPhotos(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	a, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.AddPhoto(ctx, f, u, Photo{SubjectType: "animal", SubjectID: a.ID}, "data:image/jpeg;base64,"+jpeg(100))
	if err != nil {
		t.Fatal(err)
	}
	if p.Mime != "image/jpeg" || p.Size != 104 || p.TakenOn != s.today() {
		t.Fatalf("photo %+v", p)
	}
	if again, err := s.AddPhoto(ctx, f, u, Photo{ID: p.ID, SubjectType: "animal", SubjectID: a.ID}, jpeg(5)); err != nil || again.Size != 104 {
		t.Fatalf("retry should return the saved photo: %+v %v", again, err)
	}
	mime, raw, err := s.PhotoData(ctx, f, p.ID)
	if err != nil || mime != "image/jpeg" || len(raw) != 104 {
		t.Fatalf("data %s %d %v", mime, len(raw), err)
	}
	for _, bad := range []struct{ typ, id, data, want string }{
		{"animal", a.ID, base64.StdEncoding.EncodeToString([]byte("GIF89a....")), "JPEG, PNG or WebP"},
		{"animal", a.ID, "not base64!", "isn't readable"},
		{"animal", a.ID, jpeg(MaxPhotoBytes), "too large"},
		{"plot", a.ID, jpeg(10), "animal, a batch or a house plant"},
	} {
		if _, err := s.AddPhoto(ctx, f, u, Photo{SubjectType: bad.typ, SubjectID: bad.id}, bad.data); err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%s: got %v", bad.want, err)
		}
	}
	if _, err := s.AddPhoto(ctx, f, u, Photo{SubjectType: "animal", SubjectID: "nope"}, jpeg(10)); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown animal: %v", err)
	}
	for i := 0; i < MaxPhotosPer+2; i++ {
		if _, err := s.AddPhoto(ctx, f, u, Photo{SubjectType: "animal", SubjectID: a.ID}, jpeg(10+i)); err != nil {
			t.Fatal(err)
		}
	}
	l, _ := s.Photos(ctx, f, "animal", a.ID)
	if len(l) != MaxPhotosPer {
		t.Fatalf("kept %d photos, want %d", len(l), MaxPhotosPer)
	}
	if _, _, err := s.PhotoData(ctx, f, p.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the oldest photo should be dropped: %v", err)
	}
	latest, _ := s.LatestPhotos(ctx, f)
	if latest["animal|"+a.ID] != l[0].ID {
		t.Errorf("latest %v, newest %s", latest, l[0].ID)
	}
	if err := s.DeletePhoto(ctx, f, u, l[0].ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.Photos(ctx, f, "animal", a.ID); len(l) != MaxPhotosPer-1 {
		t.Errorf("after delete %d", len(l))
	}
}

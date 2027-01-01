package pictures

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// jar is a dark product on a grey sheet, or on a busy table.
func jar(t *testing.T, busy bool) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 600, 400))
	for y := range 400 {
		for x := range 600 {
			c := color.RGBA{120, 120, 118, 255}
			if busy && (x/40+y/40)%2 == 0 {
				c = color.RGBA{10, 60, 20, 255}
			}
			if x > 250 && x < 350 && y > 100 && y < 320 {
				c = color.RGBA{150, 90, 10, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func open(t *testing.T, raw []byte) image.Image {
	img, kind, err := image.Decode(bytes.NewReader(raw))
	if err != nil || kind != "jpeg" {
		t.Fatal(kind, err)
	}
	return img
}

func TestTidy(t *testing.T) {
	raw, err := Tidy(jar(t, false), Edit{Square: true, Bright: true, White: true})
	if err != nil {
		t.Fatal(err)
	}
	img := open(t, raw)
	if b := img.Bounds(); b.Dx() != Side || b.Dy() != Side {
		t.Error(b)
	}
	if r, g, b, _ := img.At(5, 5).RGBA(); r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Error("the corner isn't white", r>>8, g>>8, b>>8)
	}
	if r, _, b, _ := img.At(Side/2, Side/2).RGBA(); b>>8 > 120 || r>>8 < 130 {
		t.Error("the product lost its colour", r>>8, b>>8)
	}
	if _, err := Tidy(jar(t, true), Edit{White: true}); !errors.Is(err, ErrBusy) {
		t.Error(err)
	}
	if raw, err := Tidy(jar(t, true), Edit{Square: true}); err != nil || open(t, raw).Bounds().Dy() != Side {
		t.Error(err)
	}
}

func TestFindKeepsOnlyWhatMayBeSoldWith(t *testing.T) {
	var host string
	asked := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a.jpg" {
			_, _ = w.Write(jar(t, false))
			return
		}
		if asked++; asked == 1 {
			_, _ = w.Write([]byte(`{"error":{"code":"cirrussearch-too-busy-error"}}`))
			return
		}
		one := func(id, index, licence, more, thumb string) string {
			return `"` + id + `":{"pageid":` + id + `,"title":"File:Ghee ` + id + `.jpg","index":` + index + `,"imageinfo":[{"thumburl":"` + thumb + `","descriptionurl":"https://commons.wikimedia.org/wiki/File:x","mime":"image/jpeg","width":1600,"height":1200,"extmetadata":{"LicenseShortName":{"value":"` + licence + `"},"Artist":{"value":"<a href='x'>A &amp; B</a>"}` + more + `}}]}`
		}
		ok := "https://" + host + "/a.jpg"
		_, _ = w.Write([]byte(`{"query":{"pages":{` + strings.Join([]string{one("1", "2", "CC BY 4.0", "", ok), one("2", "1", "CC0", "", ok), one("3", "3", "CC BY-SA 4.0", "", ok), one("4", "4", "CC BY-NC 2.0", "", ok),
			one("5", "5", "CC BY 2.0", `,"Restrictions":{"value":"trademarked"}`, ok), one("6", "6", "CC BY 2.0", "", "https://127.0.0.1/a.jpg")}, ",") + `}}}`))
	}))
	defer srv.Close()
	host = strings.TrimPrefix(srv.URL, "https://")
	f := &Finder{API: srv.URL, Host: host, HTTP: srv.Client()}
	got, err := f.Find(t.Context(), "ghee")
	if err != nil || len(got) != 2 || asked != 2 || !strings.HasPrefix(got[0].Thumb, "data:image/jpeg") || got[0].ID != "2" || got[1].Credit != "Photo: A & B, CC BY 4.0, via Wikimedia Commons" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, _, err := f.Fetch(t.Context(), "../x"); err == nil {
		t.Error("only a number is an id")
	}
}

// FARM_LIVE=1 asks the real library.
func TestLiveOpenPictures(t *testing.T) {
	if os.Getenv("FARM_LIVE") == "" {
		t.Skip("set FARM_LIVE=1")
	}
	for _, n := range []string{"ghee", "copra", "coir rope"} {
		got, err := NewFinder().Find(t.Context(), n)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(n, len(got))
		time.Sleep(6 * time.Second)
		for _, o := range got[:min(3, len(got))] {
			t.Log("  ", o.Title, "|", o.Credit)
		}
		if len(got) > 0 {
			if o, raw, err := NewFinder().Fetch(t.Context(), got[0].ID); err != nil || len(raw) < 1000 {
				t.Error(o, err)
			}
		}
	}
}

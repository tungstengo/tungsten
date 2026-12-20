package admin_test

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"

	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
)

// A photo is a JPEG most of the time: its copies are JPEGs too, in the same
// proportions and colours.
func TestAPhotoGetsJPEGCopies(t *testing.T) {
	client := newGiftApp(t)
	photo := image.NewRGBA(image.Rect(0, 0, 1600, 800))
	draw.Draw(photo, photo.Bounds(), image.NewUniform(color.RGBA{200, 40, 40, 255}), image.Point{}, draw.Src)
	draw.Draw(photo, image.Rect(800, 0, 1600, 800), image.NewUniform(color.RGBA{30, 60, 210, 255}), image.Point{}, draw.Src)
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, photo, nil); err != nil {
		t.Fatal(err)
	}
	path := jsonField(t, client.Upload("/admin/api/upload?resource=gifts&field=photos", nil,
		webtest.File{Field: "file", Name: "beach.jpg", Content: raw.Bytes()}).AssertCreated(), "path")
	id := jsonID(t, client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug", "photos": []any{map[string]any{"path": path}}}).AssertCreated())

	items, err := admin.MediaOf(client.Context(), "gifts", id, "photos")
	if err != nil || len(items) != 1 || items[0].Mime != "image/jpeg" {
		t.Fatalf("MediaOf = %+v, %v", items, err)
	}
	for _, c := range []struct {
		name, url string
		w, h      int
	}{{"thumb", items[0].Thumb, 320, 160}, {"preview", items[0].Preview, 1280, 640}} {
		img, format, err := image.Decode(bytes.NewReader([]byte(client.Get(c.url).AssertOK().Body)))
		if err != nil || format != "jpeg" {
			t.Fatalf("%s at %q: %s, %v", c.name, c.url, format, err)
		}
		if b := img.Bounds(); b.Dx() != c.w || b.Dy() != c.h {
			t.Errorf("%s is %d×%d, want %d×%d", c.name, b.Dx(), b.Dy(), c.w, c.h)
		}
		near(t, c.name+", left", img.At(c.w/4, c.h/2), 200, 40, 40)
		near(t, c.name+", right", img.At(3*c.w/4, c.h/2), 30, 60, 210)
	}
}

// near checks a colour within what JPEG's compression changes.
func near(t *testing.T, where string, c color.Color, r, g, b int) {
	t.Helper()
	got := color.NRGBAModel.Convert(c).(color.NRGBA)
	for _, d := range []int{int(got.R) - r, int(got.G) - g, int(got.B) - b} {
		if d < -6 || d > 6 {
			t.Errorf("%s: %v, want about {%d %d %d}", where, got, r, g, b)
			return
		}
	}
}

// withOrientation puts an EXIF Orientation tag in a JPEG, as a phone does.
func withOrientation(jpg []byte, o byte) []byte {
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, o, 0, 0, 0, 0, 0, 0}
	app1 := append([]byte("Exif\x00\x00"), tiff...)
	n := len(app1) + 2
	out := append([]byte{0xff, 0xd8, 0xff, 0xe1, byte(n >> 8), byte(n)}, app1...)
	return append(out, jpg[2:]...)
}

// A phone's photo, stored on its side with an EXIF orientation, gets
// upright copies and its upright size.
func TestAPhonePhotoIsTurnedUpright(t *testing.T) {
	client := newGiftApp(t)
	// As the sensor saw it: red on the left, blue on the right. Orientation
	// 6 says to turn it a quarter clockwise: red on top, blue below.
	photo := image.NewRGBA(image.Rect(0, 0, 1600, 800))
	draw.Draw(photo, photo.Bounds(), image.NewUniform(color.RGBA{200, 40, 40, 255}), image.Point{}, draw.Src)
	draw.Draw(photo, image.Rect(800, 0, 1600, 800), image.NewUniform(color.RGBA{30, 60, 210, 255}), image.Point{}, draw.Src)
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, photo, nil); err != nil {
		t.Fatal(err)
	}
	path := jsonField(t, client.Upload("/admin/api/upload?resource=gifts&field=photos", nil,
		webtest.File{Field: "file", Name: "phone.jpg", Content: withOrientation(raw.Bytes(), 6)}).AssertCreated(), "path")
	id := jsonID(t, client.PostJSON("/admin/api/r/gifts", map[string]any{"name": "Mug", "photos": []any{map[string]any{"path": path}}}).AssertCreated())

	items, err := admin.MediaOf(client.Context(), "gifts", id, "photos")
	if err != nil || len(items) != 1 {
		t.Fatalf("MediaOf = %+v, %v", items, err)
	}
	if items[0].Width != 800 || items[0].Height != 1600 {
		t.Errorf("size %d×%d, want 800×1600", items[0].Width, items[0].Height)
	}
	for _, c := range []struct {
		name, url string
		w, h      int
	}{{"thumb", items[0].Thumb, 160, 320}, {"preview", items[0].Preview, 640, 1280}} {
		img, _, err := image.Decode(bytes.NewReader([]byte(client.Get(c.url).AssertOK().Body)))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if b := img.Bounds(); b.Dx() != c.w || b.Dy() != c.h {
			t.Errorf("%s is %d×%d, want %d×%d", c.name, b.Dx(), b.Dy(), c.w, c.h)
		}
		near(t, c.name+", top", img.At(c.w/2, c.h/4), 200, 40, 40)
		near(t, c.name+", bottom", img.At(c.w/2, 3*c.h/4), 30, 60, 210)
	}
}

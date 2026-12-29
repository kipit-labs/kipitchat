package pictures

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// secret stands for what a file says beside its picture.
const secret = "48.8584N 2.2945E"

func drawing(w, h int) *image.Paletted {
	m := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.White, color.Black, color.RGBA{200, 30, 30, 255}})
	for i := range m.Pix {
		m.Pix[i] = uint8(i % 3)
	}
	return m
}

func encoded(t *testing.T, enc func(io.Writer) error) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := enc(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func jpegOf(t *testing.T, w, h int) []byte {
	return encoded(t, func(b io.Writer) error { return jpeg.Encode(b, drawing(w, h), nil) })
}

func pngOf(t *testing.T, w, h int) []byte {
	return encoded(t, func(b io.Writer) error { return png.Encode(b, drawing(w, h)) })
}

func gifOf(t *testing.T) []byte {
	return encoded(t, func(b io.Writer) error {
		return gif.EncodeAll(b, &gif.GIF{Image: []*image.Paletted{drawing(9, 6), drawing(9, 6)}, Delay: []int{5, 7}})
	})
}

// webpOf is a lossless WebP of one pixel.
func webpOf(t *testing.T) []byte {
	b, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func segment(marker byte, data string) []byte {
	return append(binary.BigEndian.AppendUint16([]byte{0xff, marker}, uint16(len(data)+2)), data...)
}

func exif(order binary.AppendByteOrder, mark string, orientation uint16) string {
	b := append([]byte("Exif\x00\x00"+mark), order.AppendUint16(nil, 42)...)
	b = order.AppendUint32(b, 8)
	b = order.AppendUint16(b, 2)
	b = append(b, make([]byte, 12)...) // another tag first
	b = order.AppendUint16(b, 0x0112)
	b = order.AppendUint16(b, 3)
	b = order.AppendUint32(b, 1)
	b = order.AppendUint16(b, orientation)
	return string(b) + "\x00\x00\x00\x00\x00\x00" + secret
}

func pngChunk(kind, data string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	return append(append(b, kind+data...), 0, 0, 0, 0)
}

func riff(chunks ...string) []byte {
	body := "WEBP"
	for i := 0; i < len(chunks); i += 2 {
		body += chunks[i] + string(binary.LittleEndian.AppendUint32(nil, uint32(len(chunks[i+1])))) + chunks[i+1]
		if len(chunks[i+1])%2 == 1 {
			body += "\x00"
		}
	}
	return []byte("RIFF" + string(binary.LittleEndian.AppendUint32(nil, uint32(len(body)))) + body)
}

// save keeps b in a new directory and returns what the picture is, and its file.
func save(t *testing.T, b []byte) (domain.Picture, []byte, error) {
	t.Helper()
	d := Dir(t.TempDir() + "/pictures")
	p, err := d.Save(t.Context(), "a", iotest.HalfReader(bytes.NewReader(b)))
	got, rerr := os.ReadFile(d.path("a"))
	if (err == nil) != (rerr == nil) {
		t.Fatalf("saved with %v, its file %v", err, rerr)
	}
	return p, got, err
}

// What the file says beside the picture goes, wherever its format lets it be, and the picture stays as it was, pixel
// for pixel.
func TestSaveLeavesOnlyThePicture(t *testing.T) {
	jpg, pic, anim, webp := jpegOf(t, 40, 20), pngOf(t, 40, 20), gifOf(t), webpOf(t)
	vp8l := string(webp[20:33])
	extended := "\x3e\x00\x00\x00\x00\x00\x00\x00\x00\x00" // EXIF, XMP, ICC, alpha and animation said
	icc := "ICC_PROFILE\x00\x01\x01profile"
	for name, c := range map[string]struct {
		in, want []byte
		p        domain.Picture
	}{
		"plain JPEG": {jpg, jpg, domain.Picture{Type: "image/jpeg", Width: 40, Height: 20}},
		"JPEG": {
			slices.Concat(jpg[:2], segment(0xe0, "JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"), segment(0xe0, "JFXX\x00"+secret),
				segment(0xe1, exif(binary.LittleEndian, "II", 1)), segment(0xe1, "http://ns.adobe.com/xap/1.0/\x00"+secret),
				segment(0xe2, icc), segment(0xe2, "MPF\x00"+secret), segment(0xed, "Photoshop 3.0\x00"+secret),
				segment(0xee, "Adobe\x00\x64\x00\x00\x00\x00\x01"), []byte{0xff}, segment(0xfe, secret), jpg[2:], []byte("ftypmp42"+secret)),
			slices.Concat(jpg[:2], segment(0xe0, "JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"), segment(0xe2, icc),
				segment(0xee, "Adobe\x00\x64\x00\x00\x00\x00\x01"), jpg[2:]),
			domain.Picture{Type: "image/jpeg", Width: 40, Height: 20},
		},
		"PNG": {
			slices.Concat(pic[:33], pngChunk("tEXt", "Comment\x00"+secret), pngChunk("eXIf", secret), pngChunk("juNk", secret), pic[33:], []byte(secret)),
			pic, domain.Picture{Type: "image/png", Width: 40, Height: 20},
		},
		"GIF": {
			slices.Concat(anim[:len(anim)-1], []byte("\x21\xfe\x10"+secret+"\x00\x21\xff\x0bXMP DataXMP\x10"+secret+"\x00\x3b"), []byte(secret)),
			anim, domain.Picture{Type: "image/gif", Width: 9, Height: 6},
		},
		"WebP": {
			riff("VP8X", extended, "ICCP", "abc", "VP8L", vp8l, "EXIF", secret, "XMP ", secret+"!", "junk", secret),
			riff("VP8X", "\x32"+extended[1:], "ICCP", "abc", "VP8L", vp8l), domain.Picture{Type: "image/webp", Width: 1, Height: 1},
		},
		"plain WebP": {webp, webp, domain.Picture{Type: "image/webp", Width: 1, Height: 1}},
		"lossy WebP": {
			riff("VP8 ", "\x00\x00\x00\x9d\x01\x2a\x20\x03\x58\x42"), riff("VP8 ", "\x00\x00\x00\x9d\x01\x2a\x20\x03\x58\x42"),
			domain.Picture{Type: "image/webp", Width: 800, Height: 600},
		},
	} {
		t.Run(name, func(t *testing.T) {
			p, got, err := save(t, c.in)
			if err != nil || p != c.p {
				t.Fatalf("saved %+v, %v; want %+v", p, err, c.p)
			}
			if !bytes.Equal(got, c.want) || bytes.Contains(got, []byte("48.8584")) {
				t.Errorf("kept %d bytes, want %d:\n%q", len(got), len(c.want), got)
			}
		})
	}
}

// A phone's photo keeps its orientation, and that alone, of its EXIF, and is as wide as it shows.
func TestSaveKeepsTheOrientation(t *testing.T) {
	jpg := jpegOf(t, 40, 20)
	for _, e := range []string{exif(binary.LittleEndian, "II", 6), exif(binary.BigEndian, "MM", 6)} {
		p, got, err := save(t, slices.Concat(jpg[:2], segment(0xe1, e), jpg[2:]))
		if err != nil || p.Width != 20 || p.Height != 40 {
			t.Fatalf("saved %+v, %v", p, err)
		}
		if bytes.Contains(got, []byte("48.8584")) || exifOrientation(got[2+4+6:]) != 6 {
			t.Errorf("kept %q", got[:60])
		}
		if m, err := jpeg.Decode(bytes.NewReader(got)); err != nil || m.Bounds().Dx() != 40 {
			t.Errorf("decoded: %v", err)
		}
	}
	for name, tiff := range map[string]string{"none": "", "cut": "MM\x00\x2a\x00\x00\x00\x08\x00\x05", "outside": "MM\x00\x2a\xff\xff\xff\xff\x00\x01",
		"not one": exif(binary.BigEndian, "MM", 9)[6:]} {
		if o := exifOrientation([]byte(tiff)); o != 1 {
			t.Errorf("%s: orientation %d", name, o)
		}
	}
}

// Only whole pictures of the four types are kept, within the limits; whatever else leaves no file.
func TestSaveRefuses(t *testing.T) {
	jpg, pic, anim, webp := jpegOf(t, 40, 20), pngOf(t, 40, 20), gifOf(t), webpOf(t)
	sized := func(w, h uint32) []byte { // a PNG that says it is w × h
		b := slices.Clone(pic)
		binary.BigEndian.PutUint32(b[16:], w)
		binary.BigEndian.PutUint32(b[20:], h)
		return b
	}
	frame := func(b []byte) []byte { // jpg's frame, twice
		i := bytes.Index(b, []byte{0xff, 0xc0})
		n := 2 + int(binary.BigEndian.Uint16(b[i+2:]))
		return slices.Concat(b[:i+n], b[i:])
	}
	for name, c := range map[string]struct {
		in   []byte
		want error
	}{
		"nothing":            {nil, domain.ErrInvalidPicture},
		"SVG":                {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), domain.ErrInvalidPicture},
		"HTML":               {[]byte("<!doctype html><script>alert(1)</script>"), domain.ErrInvalidPicture},
		"a RIFF not WebP":    {[]byte("RIFF\x24\x00\x00\x00WAVEfmt "), domain.ErrInvalidPicture},
		"half a JPEG":        {jpg[:len(jpg)-2], domain.ErrInvalidPicture},
		"a JPEG cut at FF":   {append(slices.Clone(jpg[:len(jpg)-2]), 0xff), domain.ErrInvalidPicture},
		"a JPEG of no size":  {[]byte("\xff\xd8\xff\xe0\x00\x02\xff\xd9    "), domain.ErrInvalidPicture},
		"a JPEG of two":      {frame(jpg), domain.ErrInvalidPicture},
		"a JPEG segment cut": {[]byte("\xff\xd8\xff\xe0\x00\x01\xff\xd9    "), domain.ErrInvalidPicture},
		"a JPEG adrift":      {[]byte("\xff\xd8\xff\xe0\x00\x02zz          "), domain.ErrInvalidPicture},
		"half a PNG":         {pic[:len(pic)-20], domain.ErrInvalidPicture},
		"a PNG not begun":    {append(slices.Clone(pic[:8]), pngChunk("IDAT", strings.Repeat("x", 13))...), domain.ErrInvalidPicture},
		"half a GIF":         {anim[:len(anim)-4], domain.ErrInvalidPicture},
		"a GIF of nothing":   {[]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00\x3b"), domain.ErrInvalidPicture},
		"a GIF adrift":       {[]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00\x77"), domain.ErrInvalidPicture},
		"half a WebP":        {webp[:len(webp)-3], domain.ErrInvalidPicture},
		"a WebP of nothing":  {riff("VP8X", "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"), domain.ErrInvalidPicture},
		"a WebP too short":   {riff("VP8L", "\x2f"), domain.ErrInvalidPicture},
		"a WebP not one":     {riff("VP8L", "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"), domain.ErrInvalidPicture},
		"too wide":           {sized(domain.MaxPictureSide+1, 1), domain.ErrPictureTooLarge},
		"too many pixels":    {sized(10_000, 5_001), domain.ErrPictureTooLarge},
		"no width":           {sized(0, 5), domain.ErrInvalidPicture},
		"too big": {slices.Concat(pic[:33], pngChunk("tEXt", strings.Repeat("x", domain.MaxPictureBytes)), pic[33:]),
			domain.ErrPictureTooBig},
	} {
		if _, _, err := save(t, c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	// As big as can be passes.
	if _, _, err := save(t, slices.Concat(pic[:33], pngChunk("tEXt", strings.Repeat("x", domain.MaxPictureBytes-len(pic)-12)), pic[33:])); err != nil {
		t.Errorf("at the limit: %v", err)
	}
	if _, _, err := save(t, sized(10_000, 5_000)); err != nil {
		t.Errorf("at the pixels' limit: %v", err)
	}
}

func TestFiles(t *testing.T) {
	d := Dir(t.TempDir() + "/pictures")
	if _, err := d.Open(t.Context(), "a"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("open none: %v", err)
	}
	if err := d.Remove(t.Context(), "a"); err != nil {
		t.Errorf("remove none: %v", err)
	}
	pic := pngOf(t, 2, 2)
	if _, err := d.Save(t.Context(), "a", bytes.NewReader(pic)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Save(t.Context(), "a", bytes.NewReader(gifOf(t))); err == nil {
		t.Error("saved over another")
	}
	f, err := d.Open(t.Context(), "a")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f)
	_ = f.Close()
	if !bytes.Equal(got, pic) {
		t.Error("another file than the one saved")
	}
	if err := d.Remove(t.Context(), "a"); err != nil {
		t.Error(err)
	}
	if _, err := d.Open(t.Context(), "a"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("open once removed: %v", err)
	}
	if err := os.WriteFile(string(d)+"-file", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (d + "-file").Save(t.Context(), "a", bytes.NewReader(pic)); err == nil {
		t.Error("saved under a file")
	}
}

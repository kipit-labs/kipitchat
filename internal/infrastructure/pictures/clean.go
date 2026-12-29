package pictures

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// A picture's file is a list of parts. Only those a browser needs to draw it are copied, by name: what a camera or an
// editor writes beside them (EXIF and its GPS position, XMP, IPTC, comments, texts, thumbnails), anything unknown, and
// whatever follows the picture's end (a phone's "motion photo" video) stay out.

// clean copies the picture r streams to f and returns what it is: its first bytes say its type.
func clean(r *bufio.Reader, f *os.File) (domain.Picture, error) {
	w := bufio.NewWriterSize(f, 32<<10)
	c := &cleaner{r: r, w: w}
	head, err := r.Peek(12)
	if err != nil {
		return domain.Picture{}, invalid(err)
	}
	var p domain.Picture
	switch {
	case bytes.HasPrefix(head, []byte("\xff\xd8\xff")):
		p.Type = "image/jpeg"
		p.Width, p.Height = c.jpeg()
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		p.Type = "image/png"
		p.Width, p.Height = c.png()
	case bytes.HasPrefix(head, []byte("GIF87a")), bytes.HasPrefix(head, []byte("GIF89a")):
		p.Type = "image/gif"
		p.Width, p.Height = c.gif()
	case bytes.HasPrefix(head, []byte("RIFF")) && string(head[8:]) == "WEBP":
		p.Type = "image/webp"
		p.Width, p.Height = c.webp()
	default:
		return p, domain.ErrInvalidPicture
	}
	if c.err != nil {
		return p, invalid(c.err)
	}
	if err := w.Flush(); err != nil {
		return p, err
	}
	if p.Type == "image/webp" { // its header says how long the rest is, known only now
		n, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			return p, err
		}
		_, err = f.WriteAt(binary.LittleEndian.AppendUint32(nil, uint32(n-8)), 4)
		return p, err
	}
	return p, nil
}

// invalid is err, or that the picture isn't whole when its bytes ended early.
func invalid(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return domain.ErrInvalidPicture
	}
	return err
}

// cleaner copies parts of r to w. Its first failure stays in err, and everything after it does nothing.
type cleaner struct {
	r   *bufio.Reader
	w   *bufio.Writer
	err error
}

func (c *cleaner) bad() {
	if c.err == nil {
		c.err = domain.ErrInvalidPicture
	}
}

// read is the next n bytes, zeros after a failure: n is small, 64 KB at most.
func (c *cleaner) read(n int) []byte {
	b := make([]byte, n)
	if c.err == nil {
		_, c.err = io.ReadFull(c.r, b)
	}
	return b
}

func (c *cleaner) write(b ...byte) {
	if c.err == nil {
		_, c.err = c.w.Write(b)
	}
}

// pass copies the next n bytes, or skips them.
func (c *cleaner) pass(n int64, keep bool) {
	if c.err != nil {
		return
	}
	to := io.Discard
	if keep {
		to = c.w
	}
	_, c.err = io.CopyN(to, c.r, n)
}

// jpeg copies a JPEG's segments and its scans, up to its end. Of its EXIF only the orientation stays, in a new one: a
// phone's photos lie on their side without it, and width and height are as it turns them.
func (c *cleaner) jpeg() (width, height int) {
	c.write(c.read(2)...)
	orientation := 0
	for c.err == nil {
		marker := c.marker()
		if marker == 0xd9 { // the end
			c.write(0xff, marker)
			if orientation >= 5 {
				return height, width
			}
			return width, height
		}
		size := c.read(2)
		n := int(binary.BigEndian.Uint16(size)) - 2
		if n < 0 {
			c.bad()
			return 0, 0
		}
		data := c.read(n)
		switch {
		case c.err != nil:
			return 0, 0
		case marker == 0xe1 && orientation == 0 && bytes.HasPrefix(data, []byte("Exif\x00\x00")):
			if orientation = exifOrientation(data[6:]); orientation > 1 {
				c.write([]byte("\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00")...)
				c.write(byte(orientation), 0, 0, 0, 0, 0, 0)
			}
			continue
		case marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc: // the frame
			if n < 6 || width != 0 { // one only: a second could be another size
				c.bad()
				return 0, 0
			}
			height, width = int(binary.BigEndian.Uint16(data[1:])), int(binary.BigEndian.Uint16(data[3:]))
		case !jpegNeeds(marker, data):
			continue
		}
		c.write(0xff, marker)
		c.write(size...)
		c.write(data...)
		if marker == 0xda {
			c.scan()
		}
	}
	return 0, 0
}

// marker reads the next segment's marker.
func (c *cleaner) marker() byte {
	if c.read(1)[0] != 0xff {
		c.bad()
	}
	b := c.read(1)[0]
	for b == 0xff && c.err == nil { // fill bytes
		b = c.read(1)[0]
	}
	return b
}

// scan copies a scan's data, up to the next marker that isn't one of its own.
func (c *cleaner) scan() {
	for c.err == nil {
		b, err := c.r.Peek(2) // a whole picture's last two are its end's marker
		if err != nil {
			c.err = err
			return
		}
		if b[0] == 0xff && b[1] != 0 && (b[1] < 0xd0 || b[1] > 0xd7) {
			return
		}
		c.err = c.w.WriteByte(b[0])
		_, _ = c.r.Discard(1)
	}
}

// jpegNeeds is whether a JPEG's segment, not its frame, is needed to draw it: its tables, its scans, and what its colours are.
func jpegNeeds(marker byte, data []byte) bool {
	switch marker {
	case 0xc4, 0xcc, 0xda, 0xdb, 0xdd:
		return true
	case 0xe0:
		return bytes.HasPrefix(data, []byte("JFIF\x00"))
	case 0xe2:
		return bytes.HasPrefix(data, []byte("ICC_PROFILE\x00"))
	case 0xee:
		return bytes.HasPrefix(data, []byte("Adobe"))
	}
	return false
}

// exifOrientation is the orientation (1 to 8) tiff, an EXIF's content, gives the picture: 1, as it is, without one.
func exifOrientation(tiff []byte) int {
	var order binary.ByteOrder = binary.BigEndian
	if bytes.HasPrefix(tiff, []byte("II")) {
		order = binary.LittleEndian
	}
	if len(tiff) < 8 {
		return 1
	}
	at := int64(order.Uint32(tiff[4:]))
	if at+2 > int64(len(tiff)) {
		return 1
	}
	tags := tiff[at+2:]
	for range order.Uint16(tiff[at:]) {
		if len(tags) < 12 {
			break
		}
		if order.Uint16(tags) == 0x0112 {
			if o := order.Uint16(tags[8:]); o >= 1 && o <= 8 {
				return int(o)
			}
			break
		}
		tags = tags[12:]
	}
	return 1
}

// pngChunks are the chunks of a PNG that draw it, animated or not.
var pngChunks = map[string]bool{"PLTE": true, "IDAT": true, "IEND": true, "tRNS": true, "gAMA": true, "cHRM": true, "sRGB": true,
	"iCCP": true, "cICP": true, "sBIT": true, "bKGD": true, "pHYs": true, "acTL": true, "fcTL": true, "fdAT": true}

func (c *cleaner) png() (width, height int) {
	c.write(c.read(8)...)
	ihdr := c.read(8 + 13 + 4)
	if string(ihdr[:8]) != "\x00\x00\x00\x0dIHDR" {
		c.bad()
	}
	c.write(ihdr...)
	for c.err == nil {
		head := c.read(8)
		kind := string(head[4:])
		keep := pngChunks[kind]
		if keep {
			c.write(head...)
		}
		c.pass(int64(binary.BigEndian.Uint32(head))+4, keep) // and its checksum
		if kind == "IEND" {
			break
		}
	}
	return int(binary.BigEndian.Uint32(ihdr[8:])), int(binary.BigEndian.Uint32(ihdr[12:]))
}

func (c *cleaner) gif() (width, height int) {
	head := c.read(13)
	c.write(head...)
	c.colours(head[10])
	drawn := false
	for c.err == nil {
		switch b := c.read(1)[0]; b {
		case 0x3b: // the end
			if !drawn {
				c.bad()
			}
			c.write(b)
			return int(binary.LittleEndian.Uint16(head[6:])), int(binary.LittleEndian.Uint16(head[8:]))
		case 0x2c: // a frame
			drawn = true
			frame := c.read(9)
			c.write(b)
			c.write(frame...)
			c.colours(frame[8])
			c.pass(1, true)
			c.blocks(true)
		case 0x21: // an extension: only a frame's timing and transparency, and how many times it loops
			label := c.read(1)[0]
			keep := label == 0xf9
			if label == 0xff {
				name, err := c.r.Peek(12)
				if err != nil {
					c.err = err
				}
				keep = string(name) == "\x0bNETSCAPE2.0" || string(name) == "\x0bANIMEXTS1.0"
			}
			if keep {
				c.write(b, label)
			}
			c.blocks(keep)
		default:
			c.bad()
		}
	}
	return 0, 0
}

// colours copies the table of colours flags says follows, if one does.
func (c *cleaner) colours(flags byte) {
	if flags&0x80 != 0 {
		c.pass(3<<(flags&7+1), true)
	}
}

// blocks copies a GIF's data blocks, or skips them, up to the empty one.
func (c *cleaner) blocks(keep bool) {
	for c.err == nil {
		n := c.read(1)[0]
		if keep {
			c.write(n)
		}
		if n == 0 {
			return
		}
		c.pass(int64(n), keep)
	}
}

func (c *cleaner) webp() (width, height int) {
	head := c.read(12)
	c.write(head...)
	drawn := false
	for left := int64(binary.LittleEndian.Uint32(head[4:])) - 4; left > 0 && c.err == nil; {
		chunk := c.read(8)
		n := int64(binary.LittleEndian.Uint32(chunk[4:]))
		n += n % 2 // padded
		left -= 8 + n
		kind := string(chunk[:4])
		var start []byte
		if kind == "VP8X" || kind == "VP8 " || kind == "VP8L" {
			if n < 10 {
				c.bad()
				return 0, 0
			}
			start = c.read(10)
			n -= 10
			if w, h := webpSize(kind, start); width == 0 {
				width, height = w, h
			}
		}
		switch kind {
		case "VP8X":
			start[0] &^= 0x0c // no EXIF nor XMP follows any more
		case "VP8 ", "VP8L", "ANMF":
			drawn = true
		case "ALPH", "ANIM", "ICCP":
		default:
			c.pass(n, false)
			continue
		}
		c.write(chunk...)
		c.write(start...)
		c.pass(n, true)
	}
	if !drawn {
		c.bad()
	}
	return width, height
}

// webpSize is the size the first bytes of a WebP's chunk give; zeros when they aren't one's.
func webpSize(kind string, b []byte) (width, height int) {
	switch {
	case kind == "VP8X":
		return 1 + int(b[4]) + int(b[5])<<8 + int(b[6])<<16, 1 + int(b[7]) + int(b[8])<<8 + int(b[9])<<16
	case kind == "VP8L" && b[0] == 0x2f:
		bits := binary.LittleEndian.Uint32(b[1:])
		return 1 + int(bits&0x3fff), 1 + int(bits>>14&0x3fff)
	case kind == "VP8 " && string(b[3:6]) == "\x9d\x01\x2a":
		return int(binary.LittleEndian.Uint16(b[6:]) & 0x3fff), int(binary.LittleEndian.Uint16(b[8:]) & 0x3fff)
	}
	return 0, 0
}

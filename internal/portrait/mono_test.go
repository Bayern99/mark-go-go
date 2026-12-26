package portrait

import (
	"bytes"
	"encoding/binary"
	"testing"

	"golang.org/x/image/font/sfnt"
)

func monoTable(t *testing.T, data []byte, tag string, minimum int) []byte {
	t.Helper()
	be := binary.BigEndian
	if len(data) < 12 {
		t.Fatal("missing sfnt header")
	}
	count := int(be.Uint16(data[4:]))
	if count > (len(data)-12)/16 {
		t.Fatal("truncated sfnt directory")
	}
	for i := range count {
		entry := data[12+16*i:]
		if string(entry[:4]) != tag {
			continue
		}
		off, size := be.Uint32(entry[8:]), be.Uint32(entry[12:])
		if uint64(off)+uint64(size) > uint64(len(data)) || int(size) < minimum {
			t.Fatalf("invalid %s table", tag)
		}
		return data[off:][:size]
	}
	t.Fatalf("missing %s table", tag)
	return nil
}

func TestMonoRegisteredFaces(t *testing.T) {
	var registered [][]byte
	if err := registerTypefaces(typefaces, func(data []byte, family string) error {
		if family == "IBM Plex Mono" {
			registered = append(registered, data)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	faces := []struct {
		name                        string
		weight, selection, macStyle uint16
		angle                       float64
	}{
		{"400-normal", 400, 1 << 6, 0, 0},
		{"500-normal", 500, 1 << 6, 0, 0},
		{"400-italic", 400, 1, 2, -9},
		{"700-normal", 700, 1 << 5, 1, 0},
	}
	if len(registered) != len(faces) {
		t.Errorf("registered %d Mono faces, want %d", len(registered), len(faces))
	}
	for _, face := range faces {
		t.Run(face.name, func(t *testing.T) {
			data, err := typefaces.ReadFile("fonts/ibm-plex-mono-" + face.name + ".ttf")
			if err != nil {
				t.Fatal(err)
			}
			found := 0
			for _, font := range registered {
				if bytes.Equal(data, font) {
					found++
				}
			}
			if found != 1 {
				t.Errorf("registered %d times as IBM Plex Mono, want once", found)
			}
			font, err := sfnt.Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			os2 := monoTable(t, data, "OS/2", 64)
			head := monoTable(t, data, "head", 46)
			weight := binary.BigEndian.Uint16(os2[4:])
			selection := binary.BigEndian.Uint16(os2[62:]) & (1 | 1<<5 | 1<<6 | 1<<9)
			style := binary.BigEndian.Uint16(head[44:]) & 3
			if weight != face.weight || selection != face.selection || style != face.macStyle {
				t.Errorf("weight %d, fsSelection style bits %#x, macStyle bits %#x, want %d, %#x, %#x", weight, selection, style, face.weight, face.selection, face.macStyle)
			}
			if post := font.PostTable(); post == nil || post.ItalicAngle != face.angle {
				t.Errorf("post = %+v, want italic angle %g", post, face.angle)
			}
		})
	}
}

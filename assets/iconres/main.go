// iconres embeds a standard .ico file as RT_ICON/RT_GROUP_ICON resources in
// a Windows AMD64 Go executable, using an ordinary .syso COFF object.
// No external resource compiler or third-party Go package is needed.
// Usage: go run ./assets/iconres assets/webcam.ico icon_windows_amd64.syso
package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

type iconFrame struct {
	header []byte
	data   []byte
}

func readICO(data []byte) ([]iconFrame, error) {
	if len(data) < 6 || binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		return nil, errors.New("input is not an ICO image")
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count < 1 || count > 250 || len(data) < 6+16*count {
		return nil, errors.New("invalid ICO directory")
	}
	result := make([]iconFrame, 0, count)
	for i := 0; i < count; i++ {
		h := data[6+16*i : 6+16*(i+1)]
		n := int(binary.LittleEndian.Uint32(h[8:12]))
		off := int(binary.LittleEndian.Uint32(h[12:16]))
		if n < 1 || off < 6+16*count || off > len(data) || n > len(data)-off {
			return nil, fmt.Errorf("invalid frame %d", i)
		}
		result = append(result, iconFrame{header: append([]byte(nil), h...), data: data[off : off+n]})
	}
	return result, nil
}

type sectionBuilder struct {
	data        []byte
	relocations []uint32
}

func (s *sectionBuilder) alloc(n int) uint32 {
	for len(s.data)%4 != 0 {
		s.data = append(s.data, 0)
	}
	p := uint32(len(s.data))
	s.data = append(s.data, make([]byte, n)...)
	return p
}
func (s *sectionBuilder) u16(offset uint32, x uint16) {
	binary.LittleEndian.PutUint16(s.data[offset:offset+2], x)
}
func (s *sectionBuilder) u32(offset uint32, x uint32) {
	binary.LittleEndian.PutUint32(s.data[offset:offset+4], x)
}
func (s *sectionBuilder) dir(offset uint32, count int) { s.u16(offset+14, uint16(count)) }
func (s *sectionBuilder) entry(offset, id, child uint32, subdir bool) {
	s.u32(offset, id)
	if subdir {
		child |= 0x80000000
	}
	s.u32(offset+4, child)
}
func (s *sectionBuilder) blob(entry uint32, data []byte) {
	pos := s.alloc(len(data))
	copy(s.data[pos:], data)
	s.u32(entry, pos)
	s.u32(entry+4, uint32(len(data)))
	s.relocations = append(s.relocations, entry)
}
func put16(data []byte, x uint16) []byte {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], x)
	return append(data, b[:]...)
}
func put32(data []byte, x uint32) []byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], x)
	return append(data, b[:]...)
}

func build(frames []iconFrame) []byte {
	n := len(frames)
	var s sectionBuilder
	root := s.alloc(16 + 2*8)
	icons := s.alloc(16 + n*8)
	groups := s.alloc(16 + 8)
	languages := make([]uint32, n)
	for i := range languages {
		languages[i] = s.alloc(16 + 8)
	}
	groupLanguage := s.alloc(16 + 8)
	dataEntries := make([]uint32, n)
	for i := range dataEntries {
		dataEntries[i] = s.alloc(16)
	}
	groupData := s.alloc(16)
	s.dir(root, 2)
	s.dir(icons, n)
	s.dir(groups, 1)
	s.entry(root+16, 3, icons, true)
	s.entry(root+24, 14, groups, true)
	for i, lang := range languages {
		s.dir(lang, 1)
		s.entry(icons+16+uint32(8*i), uint32(i+1), lang, true)
		s.entry(lang+16, 1033, dataEntries[i], false)
	}
	s.dir(groupLanguage, 1)
	s.entry(groups+16, 1, groupLanguage, true)
	s.entry(groupLanguage+16, 1033, groupData, false)
	group := []byte{0, 0, 1, 0}
	group = put16(group, uint16(n))
	for i, f := range frames {
		s.blob(dataEntries[i], f.data)
		group = append(group, f.header[:12]...)
		group = put16(group, uint16(i+1))
	}
	s.blob(groupData, group)
	rawSize := uint32(len(s.data))
	const headers = 60
	relPtr := uint32(headers) + rawSize
	symPtr := relPtr + uint32(10*len(s.relocations))
	out := make([]byte, 0, int(symPtr)+22)
	// IMAGE_FILE_HEADER
	out = put16(out, 0x8664)
	out = put16(out, 1)
	out = put32(out, 0)
	out = put32(out, symPtr)
	out = put32(out, 1)
	out = put16(out, 0)
	out = put16(out, 0)
	// IMAGE_SECTION_HEADER (name 8; virtual size, addr, raw size, raw ptr,
	// relocation ptr, line ptr; relocation count, line count, characteristics)
	out = append(out, []byte{'.', 'r', 's', 'r', 'c', 0, 0, 0}...)
	out = put32(out, 0)
	out = put32(out, 0)
	out = put32(out, rawSize)
	out = put32(out, headers)
	out = put32(out, relPtr)
	out = put32(out, 0)
	out = put16(out, uint16(len(s.relocations)))
	out = put16(out, 0)
	out = put32(out, 0x40000040)
	out = append(out, s.data...)
	for _, r := range s.relocations {
		out = put32(out, r)
		out = put32(out, 0)
		out = put16(out, 0x0003)
	} // AMD64 ADDR32NB
	out = append(out, []byte{'.', 'r', 's', 'r', 'c', 0, 0, 0}...)
	out = put32(out, 0)
	out = put16(out, 1)
	out = put16(out, 0)
	out = append(out, 3, 0)
	out = put32(out, 4) // empty COFF string table
	return out
}
func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: go run ./assets/iconres <icon.ico> <icon_windows_amd64.syso>")
		os.Exit(2)
	}
	ico, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	frames, err := readICO(ico)
	if err != nil {
		panic(err)
	}
	// Prevent silent reuse of a 16x16 screenshot-based placeholder.
	largest := 0
	for _, frame := range frames {
		w, h := int(frame.header[0]), int(frame.header[1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		if w > largest {
			largest = w
		}
		if h > largest {
			largest = h
		}
	}
	if largest < 64 {
		panic(fmt.Sprintf("icon is only %dpx: use the original webcam.ico or tCamView.exe", largest))
	}
	fmt.Printf("Icon contains %d sizes; largest %dpx\n", len(frames), largest)
	if err = os.WriteFile(os.Args[2], build(frames), 0644); err != nil {
		panic(err)
	}
	fmt.Printf("Embedded %d icon image(s) in %s\n", len(frames), os.Args[2])
}

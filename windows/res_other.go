//go:build !windows

// Tạo lại rsrc_windows_amd64.syso (icon, tên app, manifest nhúng vào .exe):
//
//	go run . rsrc_windows_amd64.syso
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"unicode/utf16"
)

var le = binary.LittleEndian

func toImage(c *canvas) image.Image {
	m := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
	for i, p := range c.px {
		m.SetNRGBA(i%c.w, i/c.w, color.NRGBA{uint8(p >> 16), uint8(p >> 8), uint8(p), uint8(p >> 24)})
	}
	return m
}

func iconData(size int) []byte {
	c, b := gauge(size), &bytes.Buffer{}
	if size >= 256 {
		png.Encode(b, toImage(c))
		return b.Bytes()
	}
	for _, v := range []interface{}{uint32(40), int32(size), int32(size * 2), uint16(1), uint16(32), [6]uint32{}} {
		binary.Write(b, le, v)
	}
	for y := size - 1; y >= 0; y-- {
		binary.Write(b, le, c.px[y*size:(y+1)*size])
	}
	b.Write(make([]byte, (size+31)/32*4*size))
	return b.Bytes()
}

func wide(s string) []byte {
	b := &bytes.Buffer{}
	binary.Write(b, le, append(utf16.Encode([]rune(s)), 0))
	return b.Bytes()
}

// node: một khối trong VERSIONINFO.
func node(key string, value []byte, text bool, kids ...[]byte) []byte {
	b := &bytes.Buffer{}
	pad := func() {
		for b.Len()%4 != 0 {
			b.WriteByte(0)
		}
	}
	n, typ := len(value), uint16(0)
	if text {
		n, typ = n/2, 1
	}
	binary.Write(b, le, [3]uint16{0, uint16(n), typ})
	b.Write(wide(key))
	pad()
	b.Write(value)
	for _, k := range kids {
		pad()
		b.Write(k)
	}
	out := b.Bytes()
	le.PutUint16(out, uint16(len(out)))
	return out
}

const version = "1.1" // đổi luôn 2 số trong fixed bên dưới

func versionInfo() []byte {
	fixed := &bytes.Buffer{}
	binary.Write(fixed, le, [13]uint32{0xFEEF04BD, 0x10000, 1<<16 | 1, 0, 1<<16 | 1, 0, 0x3F, 0, 0x40004, 1})
	str := func(k, v string) []byte { return node(k, wide(v), true) }
	const name = "Kim Xăng Cờ Lao"
	return node("VS_VERSION_INFO", fixed.Bytes(), false,
		node("StringFileInfo", nil, true, node("040904B0", nil, true, str("CompanyName", "porodoo"), str("FileDescription", name),
			str("FileVersion", version), str("LegalCopyright", "MIT License, porodoo"), str("OriginalFilename", "KimXangCoLao.exe"),
			str("ProductName", name), str("ProductVersion", version))),
		node("VarFileInfo", nil, true, node("Translation", []byte{9, 4, 0xB0, 4}, false)))
}

const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
<trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo>
<compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application></compatibility>
<application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
<dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
<dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2, PerMonitor</dpiAwareness>
</windowsSettings></application>
</assembly>`

type resource struct {
	kind, id uint32
	data     []byte
}

func syso() []byte {
	sizes := []int{16, 20, 24, 32, 48, 256}
	group := &bytes.Buffer{}
	binary.Write(group, le, [3]uint16{0, 1, uint16(len(sizes))})
	var all []resource
	for i, s := range sizes {
		d := iconData(s)
		all = append(all, resource{3, uint32(i + 1), d})
		group.Write([]byte{byte(s), byte(s), 0, 0, 1, 0, 32, 0}) // 256 ghi thành 0, đúng quy ước
		binary.Write(group, le, uint32(len(d)))
		binary.Write(group, le, uint16(i+1))
	}
	all = append(all, resource{14, 1, group.Bytes()}, resource{16, 1, versionInfo()}, resource{24, 1, []byte(manifest)})

	// cây thư mục 3 tầng: loại, mã, ngôn ngữ
	var kinds []uint32
	byKind := map[uint32][]int{}
	for i, r := range all {
		if byKind[r.kind] == nil {
			kinds = append(kinds, r.kind)
		}
		byKind[r.kind] = append(byKind[r.kind], i)
	}
	dir := func(b *bytes.Buffer, n int) { binary.Write(b, le, [4]uint32{0, 0, 0, uint32(n) << 16}) }
	entry := func(b *bytes.Buffer, id, off uint32) { binary.Write(b, le, [2]uint32{id, off}) }
	const sub = 1 << 31
	level2 := uint32(16 + 8*len(kinds))
	level3 := level2
	for _, k := range kinds {
		level3 += uint32(16 + 8*len(byKind[k]))
	}
	leaf := level3 + uint32(24*len(all))
	b := &bytes.Buffer{}
	dir(b, len(kinds))
	at := level2
	for _, k := range kinds {
		entry(b, k, sub|at)
		at += uint32(16 + 8*len(byKind[k]))
	}
	for _, k := range kinds {
		dir(b, len(byKind[k]))
		for _, i := range byKind[k] {
			entry(b, all[i].id, sub|(level3+uint32(24*i)))
		}
	}
	for i := range all {
		dir(b, 1)
		entry(b, 0x409, leaf+uint32(16*i))
	}
	pos := leaf + uint32(16*len(all))
	var relocs []uint32
	for _, r := range all {
		relocs = append(relocs, uint32(b.Len()))
		binary.Write(b, le, [4]uint32{pos, uint32(len(r.data)), 0, 0})
		pos += uint32(len(r.data)+7) &^ 7
	}
	for _, r := range all {
		b.Write(r.data)
		b.Write(make([]byte, (8-len(r.data)%8)%8))
	}

	// gói thành file COFF cho bộ nối của Go
	raw, out := b.Bytes(), &bytes.Buffer{}
	relAt := uint32(60 + len(raw))
	symAt := relAt + uint32(10*len(relocs))
	binary.Write(out, le, struct {
		Machine, Sections uint16
		Time, Sym, Syms   uint32
		Opt, Flags        uint16
	}{0x8664, 1, 0, symAt, 1, 0, 0})
	name := [8]byte{'.', 'r', 's', 'r', 'c'}
	binary.Write(out, le, struct {
		Name                               [8]byte
		VSize, VAddr, Size, Raw, Rel, Line uint32
		NRel, NLine                        uint16
		Flags                              uint32
	}{name, 0, 0, uint32(len(raw)), 60, relAt, 0, uint16(len(relocs)), 0, 0x40000040})
	out.Write(raw)
	for _, r := range relocs {
		binary.Write(out, le, struct {
			At, Sym uint32
			Type    uint16
		}{r, 0, 3})
	}
	binary.Write(out, le, struct {
		Name       [8]byte
		Value      uint32
		Sec        int16
		Type       uint16
		Class, Aux uint8
	}{name, 0, 1, 0, 3, 0})
	binary.Write(out, le, uint32(4))
	return out.Bytes()
}

func main() {
	if len(os.Args) == 2 {
		if err := os.WriteFile(os.Args[1], syso(), 0o644); err != nil {
			panic(err)
		}
	}
}

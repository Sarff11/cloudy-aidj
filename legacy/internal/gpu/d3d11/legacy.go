//go:build windows

package d3d11

import (
	"os"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu/d3d11/device"
)

// legacyEffects reports whether effects draw with their pixel shaders as
// before ea2f7003 and 8455e21e: turned clips masked on the CPU, effects
// without turnedCoverage, and a shader-filled glyph cut as before. Some
// AMD drivers (RDNA3, 32.0.x) break the large shader of Cloudy's liquid
// glass into blocks with the newer code (cloudy#560, #561), so it is the
// default on AMD's adapters. MYGO_GLASS_LEGACY=1 or 0 chooses either way.
var legacyEffects = sync.OnceValue(func() bool {
	switch os.Getenv("MYGO_GLASS_LEGACY") {
	case "1":
		return true
	case "0":
		return false
	}
	return defaultAdapterVendor() == vendorAMD
})

const vendorAMD = 0x1002

// defaultAdapterVendor returns the PCI vendor of DXGI's first adapter, the
// one device.New draws on, or 0 when it is not known.
func defaultAdapterVendor() uint32 {
	proc := syscall.NewLazyDLL(device.SystemDir() + `\dxgi.dll`).NewProc("CreateDXGIFactory1")
	if proc.Find() != nil {
		return 0
	}
	var factory, adapter uintptr
	if hr, _, _ := proc.Call(uintptr(unsafe.Pointer(&iidIDXGIFactory1)), uintptr(unsafe.Pointer(&factory))); failed(hr) {
		return 0
	}
	defer free(&factory)
	if failed(call(factory, factoryEnumAdapters, 0, uintptr(unsafe.Pointer(&adapter)))) {
		return 0
	}
	defer free(&adapter)
	var desc adapterDesc
	if failed(call(adapter, adapterGetDesc, uintptr(unsafe.Pointer(&desc)))) {
		return 0
	}
	return desc.VendorID
}

var iidIDXGIFactory1 = guid{0x770aae78, 0xf26f, 0x4dba, [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}

const (
	factoryEnumAdapters = 7 // IDXGIFactory::EnumAdapters
	adapterGetDesc      = 8 // IDXGIAdapter::GetDesc
)

// adapterDesc is DXGI_ADAPTER_DESC, as far as its vendor.
type adapterDesc struct {
	Description [128]uint16
	VendorID    uint32
	rest        [300]byte // the rest of it, and more
}

const (
	turnedCall = "\tif (i.transform1.w > 3.5)\n\t\treturn turnedCoverage(world, i.clip, i.clipRadii);\n"
	glyphNow   = "float glyphCov = localCoverage(i.pt.xy, i.rect, float4(0, 0, 0, 0), i.transform0.w, fr);"
	glyphOld   = "float glyphCov = i.transform0.w > 0.5 ? localCoverage(i.pt.xy, i.rect, float4(0, 0, 0, 0), 1, fr) : 1;"
)

// legacyEffectSource is s, an effect's whole pixel shader, as before
// ea2f7003 and 8455e21e (see legacyEffects).
func legacyEffectSource(s string) string {
	s = strings.Replace(s, turnedCall, "", 1)
	return strings.Replace(s, glyphNow, glyphOld, 1)
}

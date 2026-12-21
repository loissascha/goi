//go:build !gogpu && !sdl3

// Package d3d11 presents Goi display lists directly to a composition swap
// chain. Only an explicit renderer request loads the D3D compiler.
package d3d11

import (
	_ "embed"
	"fmt"
	"image"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed shader.hlsl
var shader []byte

var (
	create            = windows.NewLazySystemDLL("d3d11.dll").NewProc("D3D11CreateDevice")
	compose           = windows.NewLazySystemDLL("dcomp.dll").NewProc("DCompositionCreateDevice")
	compile           = windows.NewLazySystemDLL("d3dcompiler_47.dll").NewProc("D3DCompile")
	dxgiIID, _        = windows.GUIDFromString("{54ec77fa-1377-44e6-8c32-88fd5f44c84c}")
	factoryIID, _     = windows.GUIDFromString("{50c83a1c-e072-4c48-87b0-3630fa36a6d0}")
	compositionIID, _ = windows.GUIDFromString("{c37ea93a-e7aa-450d-b16f-9746cb0407f3}")
	textureIID, _     = windows.GUIDFromString("{6f15aaf2-d208-4e89-9ab4-489535d34f9c}")
)

// Slots follow d3d11.h, dxgi1_2.h and dcomp.h. Objects are confined to
// the window thread. All interface pointers are released in Close.
type object struct{ table *[128]uintptr }

//go:uintptrescapes
func (o *object) call(slot int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.table[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r
}
func (o *object) release() {
	if o != nil {
		o.call(2)
	}
}
func check(op string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("d3d11: %s: HRESULT %#08x", op, uint32(hr))
	}
	return nil
}

type Device struct {
	dev, ctx, swap, composition, target, root *object
	vs, ps, layout, raster, blend, constants  *object
	rtv, atlas, srv, vertices                 *object
	size, atlasSize                           image.Point
	capacity                                  int
	warp                                      bool
}

func Open(hwnd uintptr) (*Device, error) {
	return openDevice(hwnd, []uintptr{1, 5}) // hardware, then WARP
}

func openDevice(hwnd uintptr, drivers []uintptr) (*Device, error) {
	for _, proc := range []*windows.LazyProc{create, compose, compile} {
		if err := proc.Find(); err != nil {
			return nil, err
		}
	}
	d := new(Device)
	if err := d.open(hwnd, drivers); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func (d *Device) Close() {
	if d.ctx != nil {
		d.ctx.call(110)
	} // ClearState drops references to bound resources.
	if d.target != nil {
		d.target.call(3, 0)
		d.composition.call(3)
	}
	for _, o := range []*object{d.rtv, d.vertices, d.constants, d.srv, d.atlas, d.blend, d.raster, d.layout, d.ps, d.vs, d.root, d.target, d.composition, d.swap, d.ctx, d.dev} {
		o.release()
	}
	*d = Device{}
}

func (d *Device) open(hwnd uintptr, drivers []uintptr) error {
	// D3D11_CREATE_DEVICE_BGRA_SUPPORT, SDK version 7.
	for i, driver := range drivers {
		hr, _, _ := create.Call(0, driver, 0, 0x20, 0, 0, 7, uintptr(unsafe.Pointer(&d.dev)), 0, uintptr(unsafe.Pointer(&d.ctx)))
		if int32(hr) >= 0 {
			d.warp = driver == 5
			break
		}
		if i == len(drivers)-1 {
			return check("create device", hr)
		}
	}
	var dxgi, adapter, factory *object
	if err := check("IDXGIDevice", d.dev.call(0, uintptr(unsafe.Pointer(&dxgiIID)), uintptr(unsafe.Pointer(&dxgi)))); err != nil {
		return err
	}
	defer dxgi.release()
	if err := check("GetAdapter", dxgi.call(7, uintptr(unsafe.Pointer(&adapter)))); err != nil {
		return err
	}
	defer adapter.release()
	if err := check("IDXGIFactory2", adapter.call(6, uintptr(unsafe.Pointer(&factoryIID)), uintptr(unsafe.Pointer(&factory)))); err != nil {
		return err
	}
	defer factory.release()
	// DXGI_SWAP_CHAIN_DESC1: BGRA8, two flip-sequential buffers, stretch,
	// premultiplied alpha. Resize to client pixels before the first draw.
	desc := [12]uint32{1, 1, 87, 0, 1, 0, 0x20, 2, 0, 3, 1, 0}
	if err := check("CreateSwapChainForComposition", factory.call(24, uintptr(unsafe.Pointer(d.dev)), uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&d.swap)))); err != nil {
		return err
	}
	hr, _, _ := compose.Call(uintptr(unsafe.Pointer(dxgi)), uintptr(unsafe.Pointer(&compositionIID)), uintptr(unsafe.Pointer(&d.composition)))
	if err := check("DCompositionCreateDevice", hr); err != nil {
		return err
	}
	if err := check("CreateTargetForHwnd", d.composition.call(6, hwnd, 1, uintptr(unsafe.Pointer(&d.target)))); err != nil {
		return err
	}
	if err := check("CreateVisual", d.composition.call(7, uintptr(unsafe.Pointer(&d.root)))); err != nil {
		return err
	}
	if err := check("SetContent", d.root.call(15, uintptr(unsafe.Pointer(d.swap)))); err != nil {
		return err
	}
	if err := check("SetRoot", d.target.call(3, uintptr(unsafe.Pointer(d.root)))); err != nil {
		return err
	}
	if err := check("Commit", d.composition.call(3)); err != nil {
		return err
	}
	return d.pipeline()
}

type element struct {
	name                                     *byte
	index, format, slot, offset, class, step uint32
}

// Keep compiled bytecode across window reopens, never a device or HWND.
var shaders = sync.OnceValues(func() ([2][]byte, error) {
	var code [2][]byte
	for i, entry := range []string{"vs", "ps"} {
		name, _ := windows.BytePtrFromString(entry)
		target, _ := windows.BytePtrFromString(entry + "_4_0")
		var blob, report *object
		hr, _, _ := compile.Call(uintptr(unsafe.Pointer(&shader[0])), uintptr(len(shader)), 0, 0, 0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(target)), 0, 0, uintptr(unsafe.Pointer(&blob)), uintptr(unsafe.Pointer(&report)))
		defer blob.release()
		defer report.release()
		if err := check("compile "+entry, hr); err != nil {
			if report != nil {
				msg, _ := blobBytes(report)
				return code, fmt.Errorf("%w: %s", err, msg)
			}
			return code, err
		}
		var err error
		code[i], err = blobBytes(blob)
		if err != nil {
			return code, err
		}
	}
	return code, nil
})

func blobBytes(blob *object) ([]byte, error) {
	b := make([]byte, blob.call(4))
	if len(b) == 0 {
		return nil, fmt.Errorf("d3d11: empty shader blob")
	}
	return b, windows.ReadProcessMemory(windows.CurrentProcess(), blob.call(3), &b[0], uintptr(len(b)), nil)
}

func (d *Device) pipeline() error {
	code, err := shaders()
	if err != nil {
		return err
	}
	vs, ps := code[0], code[1]
	if err := check("vertex shader", d.dev.call(12, uintptr(unsafe.Pointer(&vs[0])), uintptr(len(vs)), 0, uintptr(unsafe.Pointer(&d.vs)))); err != nil {
		return err
	}
	if err := check("pixel shader", d.dev.call(15, uintptr(unsafe.Pointer(&ps[0])), uintptr(len(ps)), 0, uintptr(unsafe.Pointer(&d.ps)))); err != nil {
		return err
	}
	elements := [3]element{{format: 16}, {format: 2, offset: 8}, {format: 16, offset: 24}}
	for i, name := range []string{"POSITION", "COLOR", "TEXCOORD"} {
		elements[i].name, _ = windows.BytePtrFromString(name)
	}
	hr := d.dev.call(11, uintptr(unsafe.Pointer(&elements)), 3, uintptr(unsafe.Pointer(&vs[0])), uintptr(len(vs)), uintptr(unsafe.Pointer(&d.layout)))
	runtime.KeepAlive(elements)
	if err := check("input layout", hr); err != nil {
		return err
	}
	// Solid fill, no culling, depth clipping and scissor enabled.
	raster := [10]uint32{3, 1, 0, 0, 0, 0, 1, 1, 0, 0}
	if err := check("rasterizer", d.dev.call(22, uintptr(unsafe.Pointer(&raster)), uintptr(unsafe.Pointer(&d.raster)))); err != nil {
		return err
	}
	// ONE, INV_SRC_ALPHA for both color and alpha; write all channels.
	blend := [66]uint32{0, 0, 1, 2, 6, 1, 2, 6, 1, 15}
	if err := check("blend state", d.dev.call(20, uintptr(unsafe.Pointer(&blend)), uintptr(unsafe.Pointer(&d.blend)))); err != nil {
		return err
	}
	desc := [6]uint32{32, 0, 4}
	if err := check("constant buffer", d.dev.call(3, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&d.constants)))); err != nil {
		return err
	}
	d.ctx.call(17, uintptr(unsafe.Pointer(d.layout)))
	d.ctx.call(24, 4) // triangle list
	d.ctx.call(43, uintptr(unsafe.Pointer(d.raster)))
	d.ctx.call(11, uintptr(unsafe.Pointer(d.vs)), 0, 0)
	d.ctx.call(9, uintptr(unsafe.Pointer(d.ps)), 0, 0)
	d.ctx.call(7, 0, 1, uintptr(unsafe.Pointer(&d.constants)))
	d.ctx.call(16, 0, 1, uintptr(unsafe.Pointer(&d.constants)))
	return nil
}

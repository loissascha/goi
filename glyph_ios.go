//go:build cgo && !gogpu && !sdl3

package goi

/*
#cgo LDFLAGS: -framework CoreText -framework CoreGraphics -framework CoreFoundation
#include <CoreText/CoreText.h>
#include <CoreGraphics/CoreGraphics.h>

// Draw a system fallback into caller-owned premultiplied RGBA memory.
// Core Text can choose a regional font or Apple Color Emoji for the scalar.
static int systemGlyph(unsigned code, int size, void *pixels) {
    UniChar chars[2];
    CFIndex count = 1;
    if (code > 0xffff) {
        code -= 0x10000;
        chars[0] = 0xd800 + (code >> 10);
        chars[1] = 0xdc00 + (code & 1023);
        count = 2;
    } else chars[0] = code;
    CFStringRef text = CFStringCreateWithCharacters(NULL,chars,count);
    CTFontRef base = CTFontCreateUIFontForLanguage(kCTFontUIFontSystem,size,NULL);
    CTFontRef face = CTFontCreateForString(base,text,CFRangeMake(0,count));
    CFRelease(base);
    if (!face) { CFRelease(text); return 0; }
    CGGlyph glyphs[2];
    if (!CTFontGetGlyphsForCharacters(face,chars,glyphs,count) || !glyphs[0]) {
        CFRelease(text);
        CFRelease(face);
        return 0;
    }
    CGColorSpaceRef rgb = CGColorSpaceCreateDeviceRGB();
    CGContextRef ctx = CGBitmapContextCreate(pixels,size,size,8,size*4,rgb,
        kCGImageAlphaPremultipliedLast|kCGBitmapByteOrder32Big);
    CGColorSpaceRelease(rgb);
    int result = 0;
    if (ctx) {
        CGRect box = CTFontGetBoundingRectsForGlyphs(face,kCTFontOrientationHorizontal,glyphs,NULL,1);
        CGFloat factor = fmin(1,(size-1)/fmax(1,fmax(box.size.width,box.size.height)));
        CGContextScaleCTM(ctx,factor,factor);
        CGPoint origin = CGPointMake(size/(2*factor)-CGRectGetMidX(box),size/(2*factor)-CGRectGetMidY(box));
        CGContextSetRGBFillColor(ctx,1,1,1,1);
        CTFontDrawGlyphs(face,glyphs,&origin,1,ctx);
        CGContextRelease(ctx);
        result = (CTFontGetSymbolicTraits(face) & kCTFontTraitColorGlyphs) ? 2 : 1;
    }
    CFRelease(text);
    CFRelease(face);
    return result;
}
*/
import "C"

import (
	"image"
	"image/draw"
	"unsafe"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

func init() {
	platformFont = func(face font.Face, size int) font.Face { return &iosFace{face, size} }
}

type iosFace struct {
	font.Face
	size int
}

// As on Android, give missing wide glyphs a single em for both drawing
// and measurement. Never override an application's own glyph mapping.
func (f *iosFace) fallback(r rune) bool {
	if f.size < 2 || f.size > 256 || r < 0x2600 || r == 0xfe0f {
		return false
	}
	_, ok := f.Face.GlyphAdvance(r)
	return !ok
}

func (f *iosFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	if f.fallback(r) {
		return fixed.I(f.size), true
	}
	return f.Face.GlyphAdvance(r)
}

func (f *iosFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	if !f.fallback(r) {
		return f.Face.Glyph(dot, r)
	}
	n := f.size
	rgba := image.NewRGBA(image.Rect(0, 0, n, n))
	var mask image.Image
	switch C.systemGlyph(C.uint(r), C.int(n), unsafe.Pointer(&rgba.Pix[0])) {
	case 1:
		alpha := image.NewAlpha(rgba.Rect)
		draw.Draw(alpha, alpha.Rect, rgba, image.Point{}, draw.Src)
		mask = alpha
	case 2:
		color := image.NewNRGBA(rgba.Rect)
		draw.Draw(color, color.Rect, rgba, image.Point{}, draw.Src)
		mask = color
	default:
		b, m, p, _, _ := f.Face.Glyph(dot, r)
		return b, m, p, fixed.I(n), false
	}
	top := (f.Metrics().Ascent - f.Metrics().Descent + fixed.I(n)) / 2
	return rgba.Rect.Add(image.Pt(dot.X.Round(), (dot.Y - top).Round())), mask, image.Point{}, fixed.I(n), true
}

//go:build cgo && !sdl3

#import <UIKit/UIKit.h>

int goiSystemSymbol(const char *name,int size,void *dst) {
    @autoreleasepool {
        UIImage *image = [UIImage systemImageNamed:[NSString stringWithUTF8String:name]];
        if (!image || image.size.width <= 0 || image.size.height <= 0) return 0;
        CGColorSpaceRef rgb = CGColorSpaceCreateDeviceRGB();
        CGContextRef ctx = CGBitmapContextCreate(dst,size,size,8,size*4,rgb,
            kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big);
        CGColorSpaceRelease(rgb);
        if (!ctx) return 0;
        CGContextTranslateCTM(ctx,0,size);
        CGContextScaleCTM(ctx,1,-1);
        UIGraphicsPushContext(ctx);
        CGFloat factor = size / MAX(image.size.width,image.size.height);
        CGFloat w = image.size.width * factor, h = image.size.height * factor;
        [image drawInRect:CGRectMake((size-w)/2,(size-h)/2,w,h)];
        UIGraphicsPopContext();
        CGContextRelease(ctx);
        return 1;
    }
}

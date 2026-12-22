//go:build cgo

#import <AVFoundation/AVFoundation.h>
#import <UIKit/UIKit.h>

extern void goiCameraFrame(unsigned long long, void *, size_t, int, int, int);

static NSArray *cameras(void) {
    return [AVCaptureDeviceDiscoverySession discoverySessionWithDeviceTypes:
        @[AVCaptureDeviceTypeBuiltInWideAngleCamera, AVCaptureDeviceTypeBuiltInUltraWideCamera,
          AVCaptureDeviceTypeBuiltInTelephotoCamera, AVCaptureDeviceTypeBuiltInTrueDepthCamera]
        mediaType:AVMediaTypeVideo position:AVCaptureDevicePositionUnspecified].devices;
}

char *goiCameras(void) {
    @autoreleasepool {
        if (![NSBundle.mainBundle objectForInfoDictionaryKey:@"NSCameraUsageDescription"]) return NULL;
        NSMutableArray *list = [NSMutableArray array];
        for (AVCaptureDevice *device in cameras())
            [list addObject:@{@"ID":device.uniqueID, @"Name":device.localizedName}];
        NSData *data = [NSJSONSerialization dataWithJSONObject:list options:0 error:nil];
        return strndup(data.bytes, data.length);
    }
}

@interface GoiCamera : NSObject <AVCaptureVideoDataOutputSampleBufferDelegate> {
@public
    dispatch_queue_t queue;
    unsigned long long token;
    AVCaptureSession *session;
    AVCaptureVideoDataOutput *output;
    BOOL closed;
}
@end

@implementation GoiCamera
- (void)dealloc {
    [NSNotificationCenter.defaultCenter removeObserver:self];
    [output release];
    [session release];
    [super dealloc];
}
- (void)failed:(NSNotification *)note {
    goiCameraFrame(token,NULL,0,0,0,0);
}
- (void)rotate:(NSNotification *)note {
    // UIInterfaceOrientation and AVCaptureVideoOrientation use the same
    // landscape convention. Update on the capture queue, never during layout.
    UIInterfaceOrientation orientation = [note.object integerValue];
    if (!orientation) return;
    dispatch_async(queue, ^{
        if (self->closed) return;
        AVCaptureConnection *c = [self->output connectionWithMediaType:AVMediaTypeVideo];
        if (c.isVideoOrientationSupported) c.videoOrientation = (AVCaptureVideoOrientation)orientation;
    });
}
- (void)background:(NSNotification *)note {
    dispatch_async(queue, ^{
        if (!self->closed) {
            self->closed = YES;
            [self->session stopRunning];
            goiCameraFrame(self->token,NULL,1,0,0,0);
        }
    });
}
- (void)captureOutput:(AVCaptureOutput *)source didOutputSampleBuffer:(CMSampleBufferRef)sample
        fromConnection:(AVCaptureConnection *)connection {
    CVPixelBufferRef b = CMSampleBufferGetImageBuffer(sample);
    if (closed || !b || CVPixelBufferLockBaseAddress(b,kCVPixelBufferLock_ReadOnly)) return;
    goiCameraFrame(token,CVPixelBufferGetBaseAddress(b),CVPixelBufferGetDataSize(b),
        (int)CVPixelBufferGetWidth(b),(int)CVPixelBufferGetHeight(b),(int)CVPixelBufferGetBytesPerRow(b));
    CVPixelBufferUnlockBaseAddress(b,kCVPixelBufferLock_ReadOnly);
}
- (BOOL)start:(AVCaptureDevice *)device size:(int)size {
    session = [AVCaptureSession new];
    AVCaptureDeviceInput *input = [AVCaptureDeviceInput deviceInputWithDevice:device error:nil];
    if (!input || ![session canAddInput:input]) return NO;
    [session addInput:input];
    AVCaptureSessionPreset preset = size >= 3840 ? AVCaptureSessionPreset3840x2160 :
        size >= 1920 ? AVCaptureSessionPreset1920x1080 : size >= 1280 ? AVCaptureSessionPreset1280x720 :
        size <= 352 ? AVCaptureSessionPreset352x288 : AVCaptureSessionPreset640x480;
    if ([session canSetSessionPreset:preset]) session.sessionPreset = preset;
    output = [AVCaptureVideoDataOutput new];
    output.alwaysDiscardsLateVideoFrames = YES;
    output.videoSettings = @{(id)kCVPixelBufferPixelFormatTypeKey:@(kCVPixelFormatType_32BGRA)};
    if (![session canAddOutput:output]) return NO;
    [session addOutput:output];
    [output setSampleBufferDelegate:self queue:queue];
    [NSNotificationCenter.defaultCenter addObserver:self selector:@selector(rotate:)
        name:@"GoiCameraOrientation" object:nil];
    dispatch_async(dispatch_get_main_queue(), ^{
        for (UIScene *scene in UIApplication.sharedApplication.connectedScenes) {
            if ([scene isKindOfClass:UIWindowScene.class] && scene.activationState == UISceneActivationStateForegroundActive) {
                NSNumber *value = @(((UIWindowScene *)scene).interfaceOrientation);
                [self rotate:[NSNotification notificationWithName:@"GoiCameraOrientation" object:value]];
                break;
            }
        }
    });
    [NSNotificationCenter.defaultCenter addObserver:self selector:@selector(failed:)
        name:AVCaptureSessionRuntimeErrorNotification object:session];
    [session startRunning];
    return session.running;
}
@end

// The serial queue orders shutdown against setup and sample delivery.
// Permission may resolve after Close; the retained block checks closed.
void *goiOpenCamera(unsigned long long token, const char *idString, int width, int height) {
    @autoreleasepool {
        NSString *wanted = [NSString stringWithUTF8String:idString];
        AVCaptureDevice *device = nil;
        for (AVCaptureDevice *d in cameras()) {
            if (!*idString || [d.uniqueID isEqual:wanted]) { device = d; break; }
        }
        if (!device) return NULL;
        GoiCamera *cam = [GoiCamera new];
        cam->token = token;
        // A restart must wait for the previous stopRunning, even when the
        // application opens the camera again immediately after Close.
        static dispatch_queue_t captureQueue;
        static dispatch_once_t once;
        dispatch_once(&once, ^{
            captureQueue = dispatch_queue_create("goi.camera",DISPATCH_QUEUE_SERIAL);
        });
        cam->queue = captureQueue;
        [NSNotificationCenter.defaultCenter addObserver:cam selector:@selector(background:)
            name:UIApplicationDidEnterBackgroundNotification object:nil];
        [AVCaptureDevice requestAccessForMediaType:AVMediaTypeVideo completionHandler:^(BOOL granted) {
            dispatch_async(cam->queue, ^{
                @autoreleasepool {
                    if (!cam->closed && (!granted || ![cam start:device size:MAX(width,height)]))
                        [cam failed:nil];
                }
            });
        }];
        return cam;
    }
}

void goiCloseCamera(void *ptr) {
    GoiCamera *cam = ptr;
    // Go has already detached the frame token. The copied block retains
    // cam until AVFoundation finishes draining, without blocking UIKit.
    dispatch_async(cam->queue, ^{
        @autoreleasepool {
            cam->closed = YES;
            [cam->output setSampleBufferDelegate:nil queue:NULL];
            [cam->session stopRunning];
        }
    });
    [cam release];
}

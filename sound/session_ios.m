//go:build cgo

#import <AVFoundation/AVFoundation.h>
#import <UIKit/UIKit.h>

extern int GoiBackgroundAudio(int enable) __attribute__((weak_import));
int goiSoundBackground(int enable) {
    return GoiBackgroundAudio ? GoiBackgroundAudio(enable) : 0;
}

extern void goiAudioHidden(int hidden);
void goiObserveSession(void) {
    @autoreleasepool {
        NSNotificationCenter *c = NSNotificationCenter.defaultCenter;
        [c addObserverForName:UIApplicationDidEnterBackgroundNotification object:nil queue:nil
            usingBlock:^(NSNotification *note) { goiAudioHidden(1); }];
        [c addObserverForName:UIApplicationWillEnterForegroundNotification object:nil queue:nil
            usingBlock:^(NSNotification *note) { goiAudioHidden(0); }];
    }
}

static AVAudioSessionCategory previous;
static AVAudioSessionCategoryOptions options;

extern void goiMicPermission(uintptr_t token);
void goiRequestMic(uintptr_t token) {
    @autoreleasepool {
        [AVAudioSession.sharedInstance requestRecordPermission:^(BOOL ok) {
            goiMicPermission(token);
        }];
    }
}

void goiEndMicrophone(void) {
    @autoreleasepool {
        AVAudioSession *s = AVAudioSession.sharedInstance;
        @synchronized (s) {
            if (previous && [s.category isEqual:AVAudioSessionCategoryPlayAndRecord])
                [s setCategory:previous withOptions:options error:nil];
            [previous release];
            previous = nil;
        }
    }
}

int goiMicrophone(int enable) {
    @autoreleasepool {
        if (![NSBundle.mainBundle objectForInfoDictionaryKey:@"NSMicrophoneUsageDescription"]) return 0;
        if (!enable) return 1;
        AVAudioSession *s = AVAudioSession.sharedInstance;
        if (s.recordPermission != AVAudioSessionRecordPermissionGranted) return 0;
        @synchronized (s) {
            if ([s.category isEqual:AVAudioSessionCategoryPlayback]) return 0;
            previous = [s.category copy];
            options = s.categoryOptions;
            if (![s setCategory:AVAudioSessionCategoryPlayAndRecord error:nil] ||
                ![s setActive:YES error:nil]) {
                goiEndMicrophone();
                return 0;
            }
        }
        return 1;
    }
}

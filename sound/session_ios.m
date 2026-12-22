//go:build cgo

#import <AVFoundation/AVFoundation.h>
#import <UIKit/UIKit.h>
#import <MediaPlayer/MediaPlayer.h>

extern int GoiBackgroundAudio(int enable) __attribute__((weak_import));
extern int GoiForegroundAudio(int enable) __attribute__((weak_import));
int goiSoundForeground(int enable) {
    // Standalone hosts manage their own foreground audio session.
    return GoiForegroundAudio ? GoiForegroundAudio(enable) : 1;
}
int goiSoundBackground(int enable) {
    return GoiBackgroundAudio ? GoiBackgroundAudio(enable) : 0;
}

extern void goiAudioHidden(int hidden);
extern void goiAudioInterrupted(void);
extern void goiRemoteState(uintptr_t token,int state);
static uintptr_t owner;
static BOOL paused;
static NSMutableArray *targets;

// Run MediaPlayer changes on the main queue without blocking a Go draw
// that is waiting for the audio worker to stop.
static void playbackState(uintptr_t token,int state) {
    if (!token || token != owner) return;
    goiRemoteState(token,state);
    if (state < 0) { owner = 0; return; }
    paused = state;
    MPNowPlayingInfoCenter.defaultCenter.nowPlayingInfo = @{
        MPMediaItemPropertyTitle:[NSBundle.mainBundle objectForInfoDictionaryKey:@"CFBundleDisplayName"] ?: @"Audio",
        MPNowPlayingInfoPropertyPlaybackRate:paused ? @0 : @1
    };
}

void goiRemote(uintptr_t token) {
    dispatch_async(dispatch_get_main_queue(), ^{
        for (NSArray *pair in targets) [(MPRemoteCommand *)pair[0] removeTarget:pair[1]];
        [targets release];
        targets = nil;
        owner = token;
        if (!token) {
            MPNowPlayingInfoCenter.defaultCenter.nowPlayingInfo = nil;
            return;
        }
        targets = [NSMutableArray new];
        MPRemoteCommandCenter *center = MPRemoteCommandCenter.sharedCommandCenter;
        NSArray *commands = @[center.playCommand,center.pauseCommand,center.togglePlayPauseCommand,center.stopCommand];
        for (int i=0;i<4;i++) {
            MPRemoteCommand *command = commands[i];
            id handler = [command addTargetWithHandler:^MPRemoteCommandHandlerStatus(MPRemoteCommandEvent *event) {
                dispatch_async(dispatch_get_main_queue(), ^{
                    playbackState(token,i==3 ? -1 : i==2 ? !paused : i);
                });
                return MPRemoteCommandHandlerStatusSuccess;
            }];
            [targets addObject:@[command,handler]];
        }
        playbackState(token,0);
    });
}

void goiObserveSession(void) {
    @autoreleasepool {
        NSNotificationCenter *c = NSNotificationCenter.defaultCenter;
        [c addObserverForName:UIApplicationDidEnterBackgroundNotification object:nil queue:nil
            usingBlock:^(NSNotification *note) { goiAudioHidden(1); }];
        [c addObserverForName:UIApplicationWillEnterForegroundNotification object:nil queue:nil
            usingBlock:^(NSNotification *note) { goiAudioHidden(0); }];
        for (NSString *name in @[AVAudioSessionInterruptionNotification,AVAudioSessionRouteChangeNotification])
            [c addObserverForName:name object:nil queue:nil usingBlock:^(NSNotification *note) {
                NSDictionary *info = note.userInfo;
                if ([info[AVAudioSessionInterruptionTypeKey] integerValue] == AVAudioSessionInterruptionTypeBegan ||
                    [info[AVAudioSessionRouteChangeReasonKey] integerValue] == AVAudioSessionRouteChangeReasonOldDeviceUnavailable) {
                    goiAudioInterrupted();
                    dispatch_async(dispatch_get_main_queue(), ^{ playbackState(owner,-1); });
                }
            }];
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

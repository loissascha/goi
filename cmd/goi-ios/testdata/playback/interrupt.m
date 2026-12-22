#import <AVFoundation/AVFoundation.h>

void interruptAudio(void) {
    @autoreleasepool {
        [NSNotificationCenter.defaultCenter postNotificationName:AVAudioSessionInterruptionNotification
            object:AVAudioSession.sharedInstance
            userInfo:@{AVAudioSessionInterruptionTypeKey:@(AVAudioSessionInterruptionTypeBegan)}];
    }
}

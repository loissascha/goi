#import <AVFoundation/AVFoundation.h>

int playbackCategory(void) {
    @autoreleasepool {
        return [AVAudioSession.sharedInstance.category isEqual:AVAudioSessionCategoryPlayback];
    }
}

void interruptAudio(void) {
    @autoreleasepool {
        [NSNotificationCenter.defaultCenter postNotificationName:AVAudioSessionInterruptionNotification
            object:AVAudioSession.sharedInstance
            userInfo:@{AVAudioSessionInterruptionTypeKey:@(AVAudioSessionInterruptionTypeBegan)}];
    }
}

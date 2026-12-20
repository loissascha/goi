//go:build darwin && !ios && (sdl3 || !gogpu)

package sound

import "github.com/ebitengine/purego"

func bindAudio() error {
	lib, err := purego.Dlopen(audioToolbox, purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	for name, dst := range map[string]any{
		"AudioQueueNewInput": &createInput, "AudioQueueSetProperty": &setQueueProperty,
		"AudioQueueNewOutput": &create, "AudioQueueAllocateBuffer": &allocate,
		"AudioQueueEnqueueBuffer": &enqueue, "AudioQueueStart": &start, "AudioQueueDispose": &dispose,
	} {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			return err
		}
		purego.RegisterFunc(dst, addr)
	}
	for path, symbols := range map[string]map[string]any{
		coreAudio:      {"AudioObjectGetPropertyDataSize": &propertySize, "AudioObjectGetPropertyData": &propertyData},
		coreFoundation: {"CFStringGetCString": &stringBytes, "CFRelease": &releaseString},
	} {
		handle, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			return err
		}
		for name, dst := range symbols {
			addr, err := purego.Dlsym(handle, name)
			if err != nil {
				return err
			}
			purego.RegisterFunc(dst, addr)
		}
	}
	inputCallback = purego.NewCallback(captured)
	callback = purego.NewCallback(returned)
	return nil
}

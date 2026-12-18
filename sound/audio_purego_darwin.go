//go:build darwin && !ios && (sdl3 || !gogpu)

package sound

import "github.com/ebitengine/purego"

func bindAudio() error {
	lib, err := purego.Dlopen(audioToolbox, purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	for name, dst := range map[string]any{
		"AudioQueueNewOutput": &create, "AudioQueueAllocateBuffer": &allocate,
		"AudioQueueEnqueueBuffer": &enqueue, "AudioQueueStart": &start, "AudioQueueDispose": &dispose,
	} {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			return err
		}
		purego.RegisterFunc(dst, addr)
	}
	callback = purego.NewCallback(returned)
	return nil
}

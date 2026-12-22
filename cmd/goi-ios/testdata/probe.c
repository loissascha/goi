#include "app.h"
#include <assert.h>
#include <pthread.h>
#include <string.h>
#include <unistd.h>

extern void GoiWait(void);
extern void GoiTouch(int, long long, float, float);
extern void GoiText(const char *, int);
extern int GoiDraw(void *, int, int, float, int, float[6]);

static float handles[6];
static int draw(void *pixels, int width, int height, float scale, int fresh) {
    return GoiDraw(pixels, width, height, scale, fresh, handles);
}

static void *start(void *unused) {
    GoiStart();
    return NULL;
}

int main(int argc, char **argv) {
    alarm(15);
    pthread_t thread;
    assert(!pthread_create(&thread, NULL, start, NULL));
    GoiWait();
    static unsigned char pixels[840 * 680 * 4], initial[sizeof pixels];
    assert(draw(pixels, 840, 680, 2, 1) & 128);
    assert(memcmp(initial, pixels, sizeof pixels));
    memcpy(initial, pixels, sizeof pixels);
    assert(!(draw(pixels, 840, 680, 2, 0) & 128));
    // Same point hits the first checkbox or the draft editor.
    GoiTouch(0, 1, 36, 102);
    GoiTouch(1, 1, 36, 102);
    int flags = draw(pixels, 840, 680, 2, 0);
    if (!strcmp(argv[1], "startertext")) {
        assert((flags & 14) == 14); // editor, multiline, show keyboard
        GoiText("é", 2);
        assert(draw(pixels, 840, 680, 2, 0) & 128);
    } else {
        assert(flags & 128);
    }
    // The progress bar or word count below the tapped control must change.
    size_t offset = 2 * 300 * 840 * 4;
    assert(memcmp(initial + offset, pixels + offset, sizeof pixels - offset));
    if (flags & 2) {
        GoiText("\b", 1);
        assert(draw(pixels, 840, 680, 2, 0) & 128);
        assert(!memcmp(initial + offset, pixels + offset, sizeof pixels - offset));
        GoiText("one été three", sizeof("one été three") - 1);
        draw(pixels, 840, 680, 2, 0);
        assert(!handles[2] && !handles[5]);
        for (int i = 0; i < 2; i++) {
            GoiTouch(0, 1, 72, 39);
            GoiTouch(1, 1, 72, 39);
            draw(pixels, 840, 680, 2, 0);
        }
        float left = handles[0], right = handles[3];
        assert(handles[2] > 0 && handles[5] > 0 && left < 72 && right > 72);
        GoiTouch(10, -1, 25, handles[1] + handles[2]/2);
        draw(pixels, 840, 680, 2, 0);
        assert(handles[0] < left && handles[3] == right);
        left = handles[0];
        GoiTouch(10, 1, 240, handles[4] + handles[5]/2);
        draw(pixels, 840, 680, 2, 0);
        assert(handles[0] == left && handles[3] > right);
        GoiText("\b", 1);
        draw(pixels, 840, 680, 2, 0);
        assert(!handles[2] && !handles[5]);
        assert(!memcmp(initial + offset, pixels + offset, sizeof pixels - offset));
    }
    GoiTouch(4, 0, 0, 0);
    assert(draw(pixels, 680, 840, 2, 1) & 128);
    return 0;
}

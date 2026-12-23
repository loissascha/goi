#include "app.h"
#include <assert.h>
#include <pthread.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

extern void GoiWait(void);
extern void GoiPreferences(int,float);
extern char *GoiAccessibility(float *);
extern int GoiAccessibleAction(const char *,int,const char *);
extern void GoiSuspend(int);
extern int GoiKey(int,int);
extern void GoiTouch(int, long long, float, float);
extern void GoiText(const char *, int);
extern char *GoiPreview(int *);
extern void GoiMarked(const char *, int, int, int);
extern void GoiSelect(int,int);
extern void GoiControllerButton(int);
extern int GoiDraw(void *, int, int, float, int, float[6]);

// This driver has no UIKit run loop. All clipboard work here must run
// synchronously on the thread waiting for the frame, never the Go worker.
static pthread_t ui;
static char clipboard[128];
static int failWrite, reads;
void GoiSchedule(void) {}
const char *GoiMetalOpen(const char *source) { return NULL; }
void GoiMetalClose(void) {}
int GoiMetalPresent(int w, int h, float r, float g, float b,
                    const void *vertices, int bytes, const unsigned *batches, int count,
                    const void *atlas, int aw, int ah, int stride, int x, int y, int dx, int dy) { abort(); }
int GoiDocuments(unsigned long long id, const void *json, int length) { return 0; }
void GoiCancelDocuments(unsigned long long id) {}
int GoiClipboard(const void *src, int length, void **out, int limit) {
    assert(pthread_equal(ui, pthread_self()));
    if (length >= 0) {
        if (failWrite) return -1;
        assert(length < sizeof clipboard);
        memcpy(clipboard, src, length);
        clipboard[length] = 0;
        return 0;
    }
    reads++;
    *out = strdup(clipboard);
    return (int)strlen(clipboard);
}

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
    ui = pthread_self();
    pthread_t thread;
    assert(!pthread_create(&thread, NULL, start, NULL));
    GoiWait();
    static unsigned char pixels[840 * 680 * 4], initial[sizeof pixels];
    if (!strcmp(argv[1],"accessibility")) {
        static unsigned char screen[840 * 1800 * 4];
        float scale = 0;
        draw(screen,840,1800,2,1);
        char *snapshot = GoiAccessibility(&scale);
        assert(snapshot && strstr(snapshot,"High contrast") && strstr(snapshot,"Image title"));
        free(snapshot);
        assert(scale == 1 && !GoiAccessibility(&scale));
        assert(!GoiAccessibleAction("notes",5,"focus")); // disabled
        assert(GoiAccessibleAction("format",6,"increment"));
        draw(screen,840,1800,2,0);
        snapshot = GoiAccessibility(&scale);
        assert(snapshot && strstr(snapshot,"unavailable for PNG"));
        free(snapshot);
        assert(GoiAccessibleAction("review",6,"activate"));
        draw(screen,840,1800,2,0);
        draw(screen,840,1800,2,0);
        snapshot = GoiAccessibility(&scale);
        assert(snapshot && strstr(snapshot,"Approve") && !strstr(snapshot,"High contrast"));
        free(snapshot);
        assert(!GoiAccessibleAction("contrast",8,"activate"));
        GoiPreferences(1,1.5);
        draw(screen,840,1800,2,0);
        free(GoiAccessibility(&scale));
        assert(scale == 1.5);
        return 0;
    }
    assert(draw(pixels, 840, 680, 2, 1) & 128);
    assert(memcmp(initial, pixels, sizeof pixels));
    memcpy(initial, pixels, sizeof pixels);
    assert(!(draw(pixels, 840, 680, 2, 0) & 128));
    GoiTouch(0, 1, 36, 102);
    GoiTouch(3, 1, 36, 102);
    GoiTouch(1, 1, 36, 102);
    assert(!(draw(pixels, 840, 680, 2, 0) & (2|8|128)));
    // Same point hits the first checkbox or the draft editor.
    GoiTouch(0, 1, 36, 102);
    GoiTouch(1, 1, 36, 102);
    int flags = draw(pixels, 840, 680, 2, 0);
    if (!strcmp(argv[1], "startertext")) {
        assert((flags & 14) == 14); // editor, multiline, show keyboard
        GoiMarked("に😀",7,1,3);
        assert(draw(pixels,840,680,2,0) & 4096);
        int pos[3];
        char *preview = GoiPreview(pos);
        assert(preview && !*preview && !pos[2]);
        free(preview);
        GoiMarked("",0,0,0);
        assert(!(draw(pixels,840,680,2,0) & 4096));
        GoiText("日😀",7);
        GoiSelect(1,3);
        GoiText("本",3);
        draw(pixels,840,680,2,0);
        preview = GoiPreview(pos);
        assert(preview && !strcmp(preview,"日本") && pos[0]==2 && pos[1]==2);
        free(preview);
        GoiSelect(0,2);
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
        flags = draw(pixels, 840, 680, 2, 0);
        assert((flags & 512) && !(flags & 256) && handles[2] && !handles[5]);
        for (int i = 0; i < 2; i++) {
            GoiTouch(0, 1, 72, 39);
            GoiTouch(1, 1, 72, 39);
            draw(pixels, 840, 680, 2, 0);
        }
        float left = handles[0], right = handles[3];
        assert(handles[2] > 0 && handles[5] > 0 && left < 72 && right > 72);
        GoiSuspend(1);
        flags = draw(pixels, 840, 680, 2, 0);
        assert((flags & (256|8|2)) == (256|8|2));
        assert(handles[0] == left && handles[3] == right);
        assert(!(draw(pixels, 840, 680, 2, 0) & 8));
        GoiTouch(11, 2, 0, 0);
        assert(draw(pixels, 840, 680, 2, 0) & 256);
        assert(!strcmp(clipboard, "été") && !reads);
        GoiTouch(10, -1, 25, handles[1] + handles[2]/2);
        draw(pixels, 840, 680, 2, 0);
        assert(handles[0] < left && handles[3] == right);
        left = handles[0];
        GoiTouch(10, 1, 240, handles[4] + handles[5]/2);
        draw(pixels, 840, 680, 2, 0);
        assert(handles[0] == left && handles[3] > right);
        failWrite = 1;
        GoiTouch(11, 1, 0, 0);
        assert(draw(pixels, 840, 680, 2, 0) & 256);
        assert(!strcmp(clipboard, "été"));
        failWrite = 0;
        GoiTouch(11, 1, 0, 0);
        assert(!(draw(pixels, 840, 680, 2, 0) & (256|512)));
        assert(!strcmp(clipboard, "one été three") && !reads);
        assert(!memcmp(initial + offset, pixels + offset, sizeof pixels - offset));
        GoiTouch(11, 3, 0, 0);
        assert(draw(pixels, 840, 680, 2, 0) & 512);
        assert(reads == 1);
        assert(GoiKey(80, 1)); // Shift-Left
        assert(draw(pixels, 840, 680, 2, 0) & 256);
        assert(GoiKey(79, 0));
        assert(!(draw(pixels, 840, 680, 2, 0) & 256));
        assert(GoiKey(80, 1|4)); // Option-Shift-Left
        assert(draw(pixels, 840, 680, 2, 0) & 256);
        GoiTouch(11, 2, 0, 0);
        draw(pixels, 840, 680, 2, 0);
        assert(!strcmp(clipboard,"three"));
        GoiTouch(11, 4, 0, 0);
        assert(draw(pixels, 840, 680, 2, 0) & 256);
        GoiText("\b", 1);
        assert(!(draw(pixels, 840, 680, 2, 0) & 512));
        // A landscape keyboard can leave less height than the text area.
        // Keep the active line visible at both ends of a tall editor.
        GoiText("first", 5);
        draw(pixels, 840, 680, 2, 0);
        draw(pixels, 840, 260, 2, 1);
        draw(pixels, 840, 260, 2, 0);
        assert(handles[2] > 0 && handles[1] >= 0 && handles[1]+handles[2] <= 130);
        const char *lines = "\n2\n3\n4\n5\n6\n7\n8\n9\nlast";
        GoiText(lines, (int)strlen(lines));
        draw(pixels, 840, 260, 2, 0);
        draw(pixels, 840, 260, 2, 0);
        assert(handles[2] > 0 && handles[1] >= 0 && handles[1]+handles[2] <= 130);
    }
    GoiTouch(4, 0, 0, 0);
    GoiSuspend(0);
    flags = draw(pixels, 680, 840, 2, 1);
    assert((flags & 128) && !(flags & (2|8|256)));
    if (!strcmp(argv[1],"startertext")) {
        GoiControllerButton(20);
        assert(!(draw(pixels,680,840,2,0) & 2));
        GoiControllerButton(23);
        assert((draw(pixels,680,840,2,0) & 10)==10);
        GoiControllerButton(0);
        assert(!(draw(pixels,680,840,2,0) & 2));
    }
    return 0;
}

/* TEST ONLY. Stands in for FTDI's ftd2xx.dll on machines without a key, so that
 * the Windows USB code can be exercised in CI. It models the noise circuit with
 * rand(): never use it for real draws, and never ship it.
 *
 * It refuses to work unless the caller configures the chip as the real key needs.
 */
#include <stdlib.h>
#include <string.h>
#include <windows.h>

#define API __declspec(dllexport) ULONG WINAPI
enum { OK = 0, DEVICE_NOT_FOUND = 2, INVALID_PARAMETER = 6 };

static const char SERIAL[] = "FAKE0001";
static int opened, baud, mode, mask, pending;
static UCHAR pins[4096];
static double level = 0.3;

static int bit(void) {
    level += (rand() / (double)RAND_MAX - 0.5) / 1024;
    if (level > 1) level = 1;
    if (level < 0) level = 0;
    if (level > 0.5) {
        level = 1.84 * level - 0.84;
        return 1;
    }
    level *= 1.84;
    return 0;
}

/* Device 0 is an unrelated product with the same chip: it must be left alone. */
API FT_CreateDeviceInfoList(DWORD *n) { *n = 2; return OK; }

API FT_GetDeviceInfoDetail(DWORD i, DWORD *flags, DWORD *type, DWORD *id, DWORD *loc, char *serial, char *name, void **h) {
    if (i > 1) return DEVICE_NOT_FOUND;
    *flags = 0; *type = 8; *id = 0x04036015; *loc = i; *h = NULL;
    strcpy(serial, i ? SERIAL : "OTHER123");
    strcpy(name, i ? "Infinite Noise TRNG" : "FT240X USB FIFO");
    return OK;
}

API FT_OpenEx(void *arg, DWORD flags, void **h) {
    if (flags != 1 || strcmp(arg, SERIAL)) return DEVICE_NOT_FOUND;
    srand(GetTickCount());
    opened = 1; baud = mode = mask = pending = 0;
    *h = &opened;
    return OK;
}

API FT_Close(void *h) { opened = 0; return h == &opened ? OK : 1; }
API FT_ResetDevice(void *h) { return h == &opened ? OK : 1; }
API FT_SetTimeouts(void *h, ULONG r, ULONG w) { return h == &opened && r && w ? OK : INVALID_PARAMETER; }
API FT_SetLatencyTimer(void *h, UCHAR ms) { return h == &opened && ms >= 1 ? OK : INVALID_PARAMETER; }
API FT_SetBaudRate(void *h, ULONG b) { baud = b; return h == &opened ? OK : 1; }
API FT_SetBitMode(void *h, UCHAR m, UCHAR enable) { mask = m; mode = enable; return h == &opened ? OK : 1; }
API FT_Purge(void *h, ULONG m) { pending = 0; return h == &opened && m == 3 ? OK : INVALID_PARAMETER; }

API FT_Write(void *h, UCHAR *out, DWORD n, DWORD *done) {
    static int odd, even;
    if (h != &opened || baud != 30000 || mode != 4 || mask != 0xED || n > sizeof pins) return INVALID_PARAMETER;
    for (DWORD i = 0; i < n; i++) {
        if (out[i] != (i & 1 ? 1 : 4)) return INVALID_PARAMETER;
        if (i & 1) even = bit(); else odd = bit();
        pins[i] = out[i] | odd << 1 | even << 4;
    }
    pending = *done = n;
    Sleep(1);
    return OK;
}

API FT_Read(void *h, UCHAR *in, DWORD n, DWORD *done) {
    if (h != &opened) return 1;
    if ((int)n > pending) n = pending;
    memcpy(in, pins, n);
    pending = 0;
    *done = n;
    return OK;
}

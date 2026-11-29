//go:build darwin && cgo && !purego

package i18n

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>

static char *librikit_copy_preferred_language(CFIndex idx) {
	CFArrayRef langs = CFLocaleCopyPreferredLanguages();
	if (langs == NULL) {
		return NULL;
	}
	CFIndex count = CFArrayGetCount(langs);
	if (idx < 0 || idx >= count) {
		CFRelease(langs);
		return NULL;
	}
	CFStringRef item = (CFStringRef)CFArrayGetValueAtIndex(langs, idx);
	if (item == NULL || CFGetTypeID(item) != CFStringGetTypeID()) {
		CFRelease(langs);
		return NULL;
	}
	CFIndex maxSize = CFStringGetMaximumSizeForEncoding(CFStringGetLength(item), kCFStringEncodingUTF8) + 1;
	char *buf = (char *)malloc((size_t)maxSize);
	if (buf != NULL && !CFStringGetCString(item, buf, maxSize, kCFStringEncodingUTF8)) {
		free(buf);
		buf = NULL;
	}
	CFRelease(langs);
	return buf;
}
*/
import "C"
import "unsafe"

func detectPlatformLocaleTags() []string {
	var tags []string
	for i := range 8 {
		cstr := C.librikit_copy_preferred_language(C.CFIndex(i))
		if cstr == nil {
			break
		}
		tag := C.GoString(cstr)
		C.free(unsafe.Pointer(cstr))
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	return append(tags, detectEnvLocaleTags()...)
}

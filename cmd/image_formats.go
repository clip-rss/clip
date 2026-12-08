package main

// MyGo's bitmap decoder uses Go's image registry. Register AVIF for every
// native image consumer, including article media, favicons and font previews.
import (
	"encoding/binary"
	"fmt"

	_ "github.com/gen2brain/avif"
)

// libavif may return dimensions and empty pixels when a declared payload is
// truncated. Check the ISO BMFF box boundaries before decoding article AVIFs.
func validateReaderAVIF(data []byte) error {
	for len(data) > 0 {
		if len(data) < 8 {
			return fmt.Errorf("avif: truncated box header")
		}
		size := uint64(binary.BigEndian.Uint32(data[:4]))
		header := uint64(8)
		switch size {
		case 0:
			// A zero-sized final box extends to the end of the file.
			size = uint64(len(data))
		case 1:
			if len(data) < 16 {
				return fmt.Errorf("avif: truncated extended box header")
			}
			size, header = binary.BigEndian.Uint64(data[8:16]), 16
		}
		if size < header || size > uint64(len(data)) {
			return fmt.Errorf("avif: invalid or truncated box %q", data[4:8])
		}
		data = data[int(size):]
	}
	return nil
}

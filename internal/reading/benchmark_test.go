package reading

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkParse(b *testing.B) {
	for _, paragraphs := range []int{200, 2000} {
		b.Run(fmt.Sprintf("paragraphs-%d", paragraphs), func(b *testing.B) {
			source := strings.Repeat("<p>正文性能与位置恢复。A representative paragraph with <strong>formatting</strong> and <a href='https://example.test/'>a link</a>.</p>", paragraphs)
			b.ReportAllocs()
			b.SetBytes(int64(len(source)))
			b.ResetTimer()
			for range b.N {
				Parse(source)
			}
		})
	}
}

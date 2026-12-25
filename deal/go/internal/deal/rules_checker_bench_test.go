package deal

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkPrivateExecutableCopy(b *testing.B) {
	root := b.TempDir()
	if err := os.Chmod(root, 0o700); err != nil {
		b.Fatal(err)
	}
	b.Setenv("CAPSULECTL_PLUGIN_ROOTS", root)
	path := filepath.Join(root, "checker-bench")
	payload := bytes.Repeat([]byte("A"), 4<<20) // 4 MiB
	if err := os.WriteFile(path, payload, 0o700); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, sum, cleanup, err := privateExecutableCopy(path)
		if err != nil || len(sum) != 64 {
			cleanup()
			b.Fatalf("privateExecutableCopy: sum=%q err=%v", sum, err)
		}
		b.StopTimer()
		cleanup()
		b.StartTimer()
	}
}

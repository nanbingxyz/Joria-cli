package platform

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseOpenFiles(t *testing.T) {
	first, err := filepath.Abs(filepath.Join("A 有空格", "joria.db"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := filepath.Abs(filepath.Join("B", "joria.db"))
	if err != nil {
		t.Fatal(err)
	}

	output := fmt.Sprintf("p12\x00\nf6\x00n%s\x00\nf7\x00n%s-wal\x00\nf8\x00n%s-shm\x00\nf9\x00n%s\x00\np13\x00\nf10\x00n%s\x00\n", second, second, second, first, second)
	if got := parseOpenFiles(output); !reflect.DeepEqual(got, []string{first, second}) {
		t.Fatalf("candidates = %q", got)
	}
}

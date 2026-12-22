package main

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"
)

var update = flag.Bool("update", false, "compile prism.hlsl again")

// TestShaders checks that the embedded passes belong to the current source.
// After a change to prism.hlsl, run it once with -update.
func TestShaders(t *testing.T) {
	source, err := os.ReadFile("prism.hlsl")
	if err != nil {
		t.Fatal(err)
	}
	// Git may check the file out with Windows line endings.
	source = bytes.ReplaceAll(source, []byte("\r\n"), []byte("\n"))
	sum := fmt.Sprintf("%x\n", sha256.Sum256(source))
	mark := filepath.Join("shaders", "source.sha256")
	names := append([]string{"cover", "enlarge"}, computePasses...)
	if *update {
		var group sync.WaitGroup
		for _, name := range names {
			group.Go(func() {
				code, err := compileShader(source, name)
				if err == nil {
					err = os.WriteFile(filepath.Join("shaders", name+".dxbc"), code, 0o644)
				}
				if err != nil {
					t.Error(err)
				}
			})
		}
		group.Wait()
		if err := os.WriteFile(mark, []byte(sum), 0o644); err != nil || t.Failed() {
			t.Fatal("not updated", err)
		}
	}
	if compiled, _ := os.ReadFile(mark); string(compiled) != sum {
		t.Fatal("prism.hlsl changed. Run go test ./prism -run TestShaders -update")
	}
	for _, name := range names {
		if *update {
			continue // the test program still holds the previous passes
		}
		if err := attempt(func() {
			if code := shader(name); !bytes.HasPrefix(code, []byte("DXBC")) {
				t.Errorf("%s is not a compiled shader", name)
			}
		}); err != nil {
			t.Error(err)
		}
	}
}

func compileShader(source []byte, name string) ([]byte, error) {
	compile := system("d3dcompiler_47.dll").NewProc("D3DCompile")
	profile := map[string]string{"cover": "vs_5_0", "enlarge": "ps_5_0"}[name]
	if profile == "" {
		profile = "cs_5_0"
	}
	entry, target := append([]byte(name), 0), append([]byte(profile), 0)
	const optimize = 1 << 15
	var code, message *object
	r, _, _ := compile.Call(uintptr(unsafe.Pointer(&source[0])), uintptr(len(source)),
		0, 0, 0, uintptr(unsafe.Pointer(&entry[0])), uintptr(unsafe.Pointer(&target[0])),
		optimize, 0, uintptr(unsafe.Pointer(&code)), uintptr(unsafe.Pointer(&message)))
	defer code.release()
	defer message.release()
	if int32(r) < 0 {
		return nil, fmt.Errorf("shader %s: %s", name, blob(message))
	}
	return blob(code), nil
}

func blob(o *object) []byte {
	if o == nil {
		return nil
	}
	const pointer, size = 3, 4
	data := o.call(pointer)
	return append([]byte(nil), unsafe.Slice(*(**byte)(unsafe.Pointer(&data)), o.call(size))...)
}

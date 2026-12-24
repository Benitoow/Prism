// Prism Desktop runs the engine separately from its disposable WebView.
package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	win "golang.org/x/sys/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "--panel" && os.Args[1] != "--paused") {
		return
	}
	if err := panel(); err != nil {
		text, _ := win.UTF16PtrFromString(err.Error())
		title, _ := win.UTF16PtrFromString("Prism")
		win.MessageBox(0, text, title, 0)
	}
}

type Bridge struct {
	ctx  context.Context
	once sync.Once
}

func panel() error {
	b := &Bridge{}
	mode := options.Normal
	if os.Args[1] == "--paused" {
		mode = options.Minimised
	}
	return wails.Run(&options.App{
		WindowStartState: mode, Title: "Prism", Width: 1100, Height: 728, MinWidth: 500, MinHeight: 540, Frameless: true,
		BackgroundColour: options.NewRGB(6, 6, 18),
		AssetServer:      &assetserver.Options{Assets: assets},
		Windows:          &windows.Options{Theme: windows.Dark, WindowClassName: "PrismDesktop", ResizeDebounceMS: 20},
		OnStartup:        func(ctx context.Context) { b.ctx = ctx },
		Bind:             []interface{}{b},
	})
}

// Ready is called only after React has subscribed. EOF releases the entire
// browser process tree, even when the owner unexpectedly exits.
func (b *Bridge) Ready() {
	b.once.Do(func() {
		go func() {
			scan(os.Stdin, func(line string) { runtime.EventsEmit(b.ctx, "engine", line) })
			runtime.Quit(b.ctx)
		}()
		fmt.Fprintln(os.Stdout, `{"do":"sync"}`)
	})
}

func (b *Bridge) Send(line string) error {
	if !json.Valid([]byte(line)) {
		return errors.New("Invalid order")
	}
	_, err := fmt.Fprintln(os.Stdout, line)
	return err
}

var user32 = win.NewLazySystemDLL("user32.dll")

func (b *Bridge) Focus(window int) {
	h := uintptr(window)
	if minimized, _, _ := user32.NewProc("IsIconic").Call(h); minimized != 0 {
		user32.NewProc("ShowWindowAsync").Call(h, 9)
	}
	user32.NewProc("SetForegroundWindow").Call(h)
}

func scan(stream io.Reader, receive func(string)) {
	scanner := bufio.NewScanner(stream)
	scanner.Buffer(make([]byte, 8192), 8<<20)
	for scanner.Scan() {
		receive(scanner.Text())
	}
}

// Legacy returns only settings from the previous WinUI profile directory.
func (b *Bridge) Legacy(program string) string {
	if program == "" || filepath.Base(program) != program || filepath.VolumeName(program) != "" {
		return ""
	}
	key := program[:len(program)-len(filepath.Ext(program))]
	data, err := os.ReadFile(filepath.Join(os.Getenv("LOCALAPPDATA"), "Prism", "Profiles", key+".json"))
	if err != nil || !json.Valid(data) {
		return ""
	}
	return string(data)
}

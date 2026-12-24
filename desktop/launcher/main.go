// The controller stays small while the game is active. Only Prism.Panel
// links Wails, starts WebView2 or embeds the React bundle.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	win "golang.org/x/sys/windows"
)

func main() {
	name, _ := win.UTF16PtrFromString("Local\\PrismDesktopSession")
	handle, err := win.CreateMutex(nil, false, name)
	if handle != 0 {
		defer win.CloseHandle(handle)
	}
	if errors.Is(err, win.ERROR_ALREADY_EXISTS) {
		alert(errors.New("Prism is already running. Switch away from the game to restore the controls."))
		return
	}
	if err := supervise(); err != nil {
		alert(err)
	}
}

func alert(err error) {
	text, _ := win.UTF16PtrFromString(err.Error())
	title, _ := win.UTF16PtrFromString("Prism")
	win.MessageBox(0, text, title, 0)
}

func scan(stream io.Reader, receive func(string)) {
	scanner := bufio.NewScanner(stream)
	scanner.Buffer(make([]byte, 8192), 8<<20)
	for scanner.Scan() {
		receive(scanner.Text())
	}
}

type child struct {
	in    io.WriteCloser
	lines chan string
	done  chan error
}

func launch(path string, arg string) (*child, error) {
	cmd := exec.Command(path, arg)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: arg == "--serve"}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		return nil, err
	}
	c := &child{in, make(chan string, 32), make(chan error, 1)}
	go func() {
		scan(out, func(line string) { c.lines <- line })
		close(c.lines)
		c.done <- cmd.Wait()
	}()
	return c, nil
}

func (c *child) close() {
	c.in.Close()
	for range c.lines {
	}
	<-c.done
}

func supervise() error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	engine, err := launch(filepath.Join(filepath.Dir(path), "Prism.Engine.exe"), "--serve")
	if err != nil {
		return err
	}
	defer engine.close()
	cache := map[string]string{}
	var ui *child
	var orders <-chan string
	var transition <-chan time.Time
	var state, reason string
	var game uintptr
	ready := false
	open := func() error {
		arg := "--panel"
		// Stay out of the way while the game is open, unless there is a problem.
		if state == "waiting" || cache["note"] == "" && win.IsWindow(win.HWND(game)) {
			arg = "--paused"
		}
		child, err := launch(filepath.Join(filepath.Dir(path), "Prism.Panel.exe"), arg)
		if err != nil {
			return err
		}
		ui, orders, ready = child, child.lines, false
		return nil
	}
	if err = open(); err != nil {
		return err
	}
	defer func() {
		if ui != nil {
			ui.close()
		}
	}()
	for {
		select {
		case <-transition:
			transition = nil
			if state == "projecting" && ui != nil {
				old := ui
				ui, orders, ready = nil, nil, false
				go old.close()
			} else if ui == nil && state != "projecting" {
				if err = open(); err != nil {
					return err
				}
			}
		case line, ok := <-orders:
			if !ok {
				return nil
			}
			if line == `{"do":"sync"}` {
				ready = true
				for _, key := range []string{"hello", "settings", "state", "recording", "stats", "note"} {
					if cached := cache[key]; cached != "" {
						fmt.Fprintln(ui.in, cached)
					}
				}
				continue
			}
			var request struct{ Do string }
			if json.Unmarshal([]byte(line), &request) == nil && request.Do != "" {
				if request.Do == "start" {
					delete(cache, "stats")
				}
				fmt.Fprintln(engine.in, line)
			}
		case line, ok := <-engine.lines:
			if !ok {
				if reason != "" && cache["hello"] == "" {
					return errors.New(reason)
				}
				// The deferred close waits for the same result.
				err := <-engine.done
				engine.done <- err
				if err != nil {
					return errors.New("The Prism engine stopped unexpectedly. Start Prism again.")
				}
				return nil
			}
			var event struct {
				Event string
				Data  json.RawMessage
			}
			if json.Unmarshal([]byte(line), &event) != nil {
				continue
			}
			switch event.Event {
			case "hello", "settings", "recording", "stats", "state", "note":
				cache[event.Event] = line
			}
			if event.Event == "note" {
				json.Unmarshal(event.Data, &reason)
			}
			if event.Event == "state" {
				var status struct {
					State  string
					Window uintptr
				}
				json.Unmarshal(event.Data, &status)
				if status.Window != 0 {
					game = status.Window
				}
				// Debounce focus changes. A stalled capture may never report stats.
				if status.State != state {
					state = status.State
					transition = nil
					if state == "projecting" {
						delete(cache, "note")
						if ui != nil {
							transition = time.After(350 * time.Millisecond)
						}
					} else if ui == nil {
						transition = time.After(750 * time.Millisecond)
					}
				}
			}
			if ready {
				fmt.Fprintln(ui.in, line)
			}
		}
	}
}

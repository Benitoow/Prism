// Prism enlarges a game window to the display and can create frames between
// the ones the game draws. It only sees the finished image, like a camera.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

const version = "0.3"

func main() {
	// Windows ties windows, hotkeys and their messages to one thread.
	runtime.LockOSThread()
	executable, _ := os.Executable()
	a := newApp()
	var (
		useAMD   = flag.Bool("amd", false, "use the newest AMD FSR this graphics card supports")
		generate = flag.Bool("framegen", false, "use Prism's frame generation")
		serve    = flag.Bool("serve", false, "take orders from another program, see docs/PROTOCOL.md")
		test     = flag.Bool("test", false, "check this computer with generated images")
		bench    = flag.Bool("bench", false, "measure every feature on this graphics card")
		read     = flag.Bool("report", false, "summarize a recording, by default the newest")
		probe    = flag.Uint64("probe", 0, "project a window `handle` behind all others")
		observe  = flag.Uint64("observe", 0, "record a window `handle` without projecting it")
		seconds  = flag.Float64("seconds", 60, "duration of --probe and --observe")
		log      = flag.String("log", "", "recording `file` for --probe and --observe")
	)
	flag.StringVar(&a.runtime, "runtime", filepath.Join(filepath.Dir(executable), "amd"), "`directory` with AMD's signed files")
	flag.Parse()
	const perMonitorV2 = ^uintptr(3)
	setDpiAwareness.Call(perMonitorV2)
	if *serve {
		a.outlet = newOutlet(os.Stdout)
	}

	closing := make(chan os.Signal, 1)
	signal.Notify(closing, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-closing
		a.abandon()
	}()

	var err error
	if *read {
		err = printReport(flag.Arg(0), os.Stdout)
	} else if _, err = a.device(); err == nil {
		interactive := !*test && !*bench && *observe == 0 && *probe == 0
		if interactive {
			a.settings = loadSettings()
		}
		if *useAMD && len(a.upscalings()) > 1 {
			a.Upscaling = a.upscalings()[1].Name
		}
		if *generate {
			a.Frames = framesPrism
		}
		a.settings = a.fitting(a.settings)
		switch {
		case *test:
			err = a.selfTest(*useAMD)
		case *bench:
			err = a.bench()
		case *observe != 0:
			err = a.observe(hwnd(*observe), *log, *seconds)
		case *probe != 0:
			err = a.probe(hwnd(*probe), *log, *seconds)
		case *serve:
			a.serve(os.Stdin)
		default:
			err = a.interact()
		}
	}
	a.recorder.stop()
	a.release()
	if err != nil {
		a.note(err.Error())
	}
	if a.outlet != nil {
		a.outlet.close()
	}
	close(a.done)
	if err != nil {
		os.Exit(1)
	}
}

// observe records a window without projecting it.
func (a *app) observe(window hwnd, log string, seconds float64) error {
	if log == "" {
		log = automaticRecording()
	}
	if err := a.startRecording(window, log); err != nil {
		return err
	}
	end := time.Now().Add(time.Duration(seconds * float64(time.Second)))
	for time.Now().Before(end) && window.exists() && !a.inbox.interrupted() {
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

// probe measures a projection without covering the window on screen.
func (a *app) probe(window hwnd, log string, seconds float64) error {
	if !window.exists() {
		return errors.New("This window no longer exists.")
	}
	a.study(window)
	if log != "" {
		if err := a.startRecording(window, log); err != nil {
			return err
		}
	}
	s, err := a.open(rect{})
	if err != nil {
		return err
	}
	defer s.close()
	err = s.run(seconds * 1000)
	fmt.Printf("%d images captured, %d created\n", s.count, s.created)
	return err
}

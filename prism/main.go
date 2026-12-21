// Prism enlarges a game window to the display and can create frames between
// the ones the game draws. It only sees the finished image, like a camera.
package main

import (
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

var hotkeys = []struct {
	command command
	key     uintptr
	name    string
	help    string
}{
	{commandToggle, 0x7a, "F11", "Start or stop"},
	{commandGenerate, 0x76, "F7", "Frame generation: off, Prism, AMD"},
	{commandUpscale, 0x79, "F10", "Upscaling: Spatial or AMD FSR"},
	{commandSharpen, 0x78, "F9", "Sharpness"},
	{commandRecord, 0x77, "F8", "Record performance"},
	{commandQuit, 0x7b, "F12", "Quit"},
}

func main() {
	// Windows ties windows, hotkeys and their messages to one thread.
	runtime.LockOSThread()
	executable, _ := os.Executable()
	a := &app{settings: settings{strength: 1}}
	var (
		useAMD    = flag.Bool("amd", false, "start with AMD FSR")
		generate  = flag.Bool("framegen", false, "start with Prism's frame generation")
		test      = flag.Bool("test", false, "check this computer with generated images")
		bench     = flag.Bool("bench", false, "measure every feature on this graphics card")
		summarize = flag.Bool("report", false, "summarize a recording, by default the newest")
		probe     = flag.Uint64("probe", 0, "project a window `handle` behind all others")
		observe   = flag.Uint64("observe", 0, "record a window `handle` without projecting it")
		seconds   = flag.Float64("seconds", 60, "duration of --probe and --observe")
		log       = flag.String("log", "", "recording `file` for --probe and --observe")
	)
	flag.StringVar(&a.runtime, "runtime", filepath.Join(filepath.Dir(executable), "amd"), "`directory` with AMD's signed files")
	flag.Parse()
	if *useAMD {
		a.upscale = 1
	}
	if *generate {
		a.generate = generatePrism
	}
	const perMonitorV2 = ^uintptr(3)
	setDpiAwareness.Call(perMonitorV2)
	const multithreaded = 1
	roInitialize.Call(multithreaded)

	// Closing the console skips the cleanup below. Windows would keep tracing.
	closing := make(chan os.Signal, 1)
	signal.Notify(closing, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-closing
		if a.recorder.active() {
			stopTrace()
		}
		os.Exit(0)
	}()

	var err error
	switch {
	case *summarize:
		err = report(flag.Arg(0))
	case *test:
		err = a.selfTest()
	case *bench:
		err = a.bench()
	case *observe != 0:
		err = a.observe(hwnd(*observe), *log, *seconds)
	case *probe != 0:
		err = a.probe(hwnd(*probe), *log, *seconds)
	default:
		err = a.interact()
	}
	a.recorder.stop()
	a.release()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func (a *app) interact() error {
	go shaders() // ready before the first projection
	fmt.Printf("PRISM %s   Hold Ctrl + Alt and press:\n", version)
	for _, k := range hotkeys {
		const control, alt, noRepeat = 2, 1, 0x4000
		if !isTrue(registerHotKey, 0, uintptr(k.command), control|alt|noRepeat, k.key) {
			return fmt.Errorf("%s is taken by another program. Close other copies of Prism.", k.name)
		}
		fmt.Printf("  %-4s %s\n", k.name, k.help)
	}
	if _, err := a.device(); err != nil {
		return err
	}
	a.upscale = min(a.upscale, a.versions())
	fmt.Printf("%s   %s\n", a.gpu.name, a.describe())
	const forever = ^uint32(0)
	for {
		waitInput(forever)
		for _, c := range pressed() {
			switch window := foreground(); c {
			case commandQuit:
				return nil
			case commandToggle:
				if a.project(window) {
					return nil
				}
				fmt.Println("Ready. Focus the game and press Ctrl + Alt + F11.")
			default:
				a.change(c, window)
				if c != commandRecord {
					fmt.Println(a.describe())
					status.show(window, monitorOf(window).bounds, "Prism    /    Ready", a.describe())
				}
			}
		}
	}
}

// versions counts the FSR versions this card supports.
func (a *app) versions() int {
	if a.api == nil {
		return 0
	}
	return len(a.api.upscalers)
}

// observe records a window without projecting it.
func (a *app) observe(window hwnd, log string, seconds float64) error {
	if log == "" {
		log = automaticRecording()
	}
	if err := a.recorder.start(window, log, nil); err != nil {
		return err
	}
	fmt.Println("Recording to", log)
	for end := time.Now().Add(time.Duration(seconds * float64(time.Second))); time.Now().Before(end) && window.exists(); {
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

// probe measures a projection without covering the window on screen.
func (a *app) probe(window hwnd, log string, seconds float64) error {
	if _, err := a.device(); err != nil {
		return err
	}
	a.upscale = min(a.upscale, a.versions())
	if log != "" {
		if err := a.recorder.start(window, log, a.gpu); err != nil {
			return err
		}
	}
	s, err := a.open(window, rect{}, true)
	if err != nil {
		return err
	}
	defer s.close()
	_, err = s.run(seconds * 1000)
	fmt.Printf("%d images captured, %d created\n", s.count, s.created)
	return err
}

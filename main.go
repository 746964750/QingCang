package main

import (
	"context"
	_ "embed"
	"log"
	"runtime"
	"time"

	"github.com/egoist/mygo"

	"jijin/internal/api"
	"jijin/internal/desktop"
)

//go:embed resources/icon.png
var trayIcon []byte

// Greeter is callable from the frontend: `mygo generate` turns its methods
// into typed TypeScript functions in src/mygo.ts.
type Greeter struct{}

// Greet returns a greeting for name.
func (Greeter) Greet(name string) string {
	if name == "" {
		name = "stranger"
	}
	return "Hello, " + name + "! This message comes from Go."
}

// SystemInfo describes the machine the app runs on.
type SystemInfo struct {
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	GoVersion string `json:"goVersion"`
}

// Info returns information about the system.
func (Greeter) Info() SystemInfo {
	return SystemInfo{OS: runtime.GOOS, Arch: runtime.GOARCH, GoVersion: runtime.Version()}
}

// Tick is sent to the page every second.
var Tick = mygo.NewEvent[time.Time]("tick")

func main() {
	mygo.Bind(Greeter{})
	desk := desktop.New()
	svc := api.New(desk)
	mygo.Bind(svc)
	mygo.Bind(desk)

	mygo.App.WhenReady(func() {
		if err := svc.Start(context.Background()); err != nil {
			log.Printf("api: start failed: %v", err)
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			// Started by the login item: stay in the tray until asked for.
			Hidden:          mygo.App.WasOpenedAtLogin(),
			Title:           "晴仓",
			Width:           1440,
			Height:          900,
			MinWidth:        960,
			MinHeight:       640,
			BackgroundColor: "light-dark(#f6f7f9, #0f1115)", // the page's --bg in src/style.css
			// Opens where the user left it last time. Bumping the key once
			// resets the P0 960x640 window to the P1 1440x900 layout.
			StateKey: "main-p1",
			// The frontend: devUrl during `mygo dev`, frontendDist
			// embedded by `mygo build` otherwise (see mygo.json).
			URL: "/",
		})
		if err := desk.Attach(win, trayIcon); err != nil {
			log.Printf("desktop: tray unavailable: %v", err)
		}
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			_ = svc.Close()
		})
		go func() {
			for t := range time.Tick(time.Second) {
				if Tick.Emit(win, t) != nil {
					return // the window was closed
				}
			}
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

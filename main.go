package main

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"inkperch/internal/board"
	"inkperch/internal/nativeble"
)

//go:embed all:web/dist
var frontend embed.FS

type Desktop struct {
	tray  *mygo.Tray
	win   *mygo.Window
	title string
}

func (d *Desktop) toggle() {
	if d.win == nil {
		d.open()
		return
	}
	if d.win.IsVisible() {
		d.win.Close()
	} else {
		d.win.Show()
	}
}
func (d *Desktop) open() {
	if d.win != nil {
		d.win.Show()
		return
	}
	d.win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: d.tray, Width: 380, Height: 540, Focusable: true, Popover: true, URL: "mygo://localhost/"})

	d.win.OnClosed(func() { d.win = nil })
}
func (d *Desktop) refresh(n int) {
	title := " InkPerch"
	if n > 0 {
		title = " " + strconv.Itoa(n) + " 待处理"
	}
	if d.title != title {
		d.title = title
		d.tray.SetTitle(title)
	}
}
func icon() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{A: 255}
	for _, r := range []image.Rectangle{image.Rect(4, 4, 28, 7), image.Rect(4, 25, 28, 28), image.Rect(4, 4, 7, 28), image.Rect(25, 4, 28, 28), image.Rect(10, 11, 22, 14), image.Rect(10, 17, 18, 20)} {
		draw.Draw(img, r, image.NewUniform(ink), image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
func main() {
	resources, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		log.Fatal(err)
	}
	hookPath := filepath.Join(resources, "inkperch-hook")
	app, err := NewApp(board.Home(), hookPath, nativeble.New())
	if err != nil {
		log.Fatal(err)
	}
	d := &Desktop{}
	mygo.App.SetName("InkPerch")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	assets, err := fs.Sub(frontend, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	mygo.SetFrontend(assets)
	app.onChange = func(n int) { mygo.RunOnMain(func() { d.refresh(n) }) }
	mygo.Bind(app)
	mygo.App.WhenReady(func() {
		d.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: icon(), IconIsTemplate: true, ToolTip: "InkPerch · 会话看板"})
		if err != nil {
			log.Fatal(err)
		}
		d.refresh(0)
		d.tray.OnClick(d.toggle)
		menu := mygo.NewMenu([]*mygo.MenuItem{{Label: "打开 InkPerch", Click: func(*mygo.MenuItem, *mygo.Window) { d.open() }}, mygo.Separator(), {Label: "退出 InkPerch", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }}})
		if runtime.GOOS == "linux" {
			d.tray.SetMenu(menu)
		} else {
			d.tray.OnRightClick(func() { d.tray.SetMenu(menu); defer d.tray.SetMenu(nil); d.tray.PopUpMenu() })
		}
		go app.run()
		if len(os.Args) == 2 && os.Args[1] == "--smoke-test" {
			d.open()
			go func(page *mygo.Page) {
				defer mygo.App.Quit()
				for range 20 {
					time.Sleep(250 * time.Millisecond)
					ok, err := mygo.EvalAs[bool](page, `document.querySelector('main') !== null && document.styleSheets.length>0 && document.querySelector('[role=alert]')===null && document.body.dataset.ready==='true'`)
					if err == nil && ok {
						log.Printf("InkPerch smoke: UI ready, source=%t, rows=%d", app.View().OK, len(app.View().Rows))
						return
					}
				}
				log.Print("InkPerch smoke: WebView not ready")
			}(d.win.Page())
		}
		mygo.Power.OnResume(func() { go app.radio.Resume(); go app.Reload() })
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { app.close(); d.tray.Destroy() })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// Command geodice is the offline desktop version for Windows. It shows the
// interface in a WebView2 window that is cut off from the network, and opens
// no port.
package main

import (
	_ "embed"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"

	"github.com/MrCruello/geodice/internal/app"
	"github.com/MrCruello/geodice/web"
)

var version = "dev"

//go:embed selftest.js
var selfTest string

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	runtime.LockOSThread() // window messages belong to one thread

	report := ""
	if len(args) == 2 && args[0] == "--self-test" {
		report = args[1]
	} else if len(args) > 0 {
		alert("This program has no command line options. Use geodice-cli.exe instead.")
		return 2
	}

	if v, err := webviewloader.GetInstalledVersion(); err != nil || v == "" {
		alert("geodice needs the Microsoft Edge WebView2 Runtime, which is missing on this computer.\n\n" +
			"It is a free download from Microsoft: search for \"WebView2 Runtime\". Until then, geodice-cli.exe works without it.")
		return 1
	}

	// The page may not load anything from the network. These switches also
	// silence the browser engine's own background traffic: every request
	// goes to a proxy that does not exist.
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS",
		"--proxy-server=http://127.0.0.1:9 --proxy-bypass-list=<-loopback> --disable-background-networking "+
			"--disable-component-update --disable-domain-reliability --no-pings --disable-features=msSmartScreenProtection")

	// The engine insists on a profile folder. Nothing in it is worth keeping.
	data, err := os.MkdirTemp("", "geodice-")
	if err != nil {
		alert("geodice could not create a temporary folder: " + err.Error())
		return 1
	}
	defer func() {
		// The engine would keep its files in use until this program ends.
		stopEngine()
		for range 100 {
			if os.RemoveAll(data) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()

	scale := 1.0
	if p := windows.NewLazySystemDLL("user32.dll").NewProc("GetDpiForSystem"); p.Find() == nil {
		if dpi, _, _ := p.Call(); dpi > 0 {
			scale = float64(dpi) / 96
		}
	}
	width, height := uint(1080*scale), uint(780*scale)
	// Stay inside small screens, and leave room for the taskbar.
	metric := windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetrics")
	if x, _, _ := metric.Call(0); x > 0 {
		width = min(width, uint(x))
	}
	if y, _, _ := metric.Call(1); y > 0 {
		height = min(height, uint(y)-uint(y)/8)
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  data,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title: "geodice " + version, Width: width, Height: height, IconId: 1, Center: true,
		},
	})
	if w == nil {
		alert("geodice could not open its window.")
		return 1
	}
	defer w.Destroy()

	fail := func(err error) int {
		alert("geodice could not start: " + err.Error())
		return 1
	}
	if err := w.Bind("geodiceCall", app.Call); err != nil {
		return fail(err)
	}
	code := 0
	if report != "" {
		err := w.Bind("geodiceReport", func(ok bool, text string) error {
			if !ok {
				code = 1
			}
			return os.WriteFile(report, []byte(text), 0o644)
		})
		if err != nil {
			return fail(err)
		}
		if err := w.Bind("geodiceQuit", w.Terminate); err != nil {
			return fail(err)
		}
		w.Init(selfTest)
	}
	w.SetHtml(web.SinglePage())
	w.Run()
	return code
}

// stopEngine ends the WebView2 processes that this program started. They use a
// profile of their own, so no other program depends on them.
func stopEngine() {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ParentProcessID != windows.GetCurrentProcessId() ||
			!strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "msedgewebview2.exe") {
			continue
		}
		if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, e.ProcessID); err == nil {
			windows.TerminateProcess(h, 0)
			windows.WaitForSingleObject(h, 5000)
			windows.CloseHandle(h)
		}
	}
}

func alert(text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("geodice")
	windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONINFORMATION)
}

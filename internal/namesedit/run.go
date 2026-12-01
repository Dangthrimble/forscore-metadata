package namesedit

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"time"

	"github.com/Dangthrimble/forscore-metadata/internal/names"
)

// ErrUsage marks a command-line usage error.
var ErrUsage = errors.New("usage")

// Editor is a running local dictionary editor.
type Editor struct {
	Path string
	URL  string

	server *http.Server
	errCh  chan error
}

// Start resolves the dictionary, starts the local editor and opens its browser
// URL. Call Close when editing is finished.
func Start(kind Kind, args []string) (*Editor, error) {
	var flagPath string
	if len(args) > 1 {
		return nil, fmt.Errorf("%w: %s", ErrUsage, kind.Usage)
	}
	if len(args) == 1 {
		flagPath = args[0]
	}
	path, err := kind.Resolve(flagPath)
	if err != nil {
		return nil, err
	}
	cfg, err := names.LoadConfig()
	if err != nil {
		return nil, err
	}
	fromConfig := strings.TrimSpace(flagPath) == "" && kind.Configured(cfg) != ""

	var dict *names.Dictionary
	if _, err := os.Stat(path); err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		if fromConfig {
			return nil, fmt.Errorf("configured dictionary not found: %s", path)
		}
		dict = names.NewEmpty(path)
	} else {
		dict, err = names.Load(path)
		if err != nil {
			return nil, err
		}
	}

	token, err := randomToken()
	if err != nil {
		return nil, err
	}
	srv := &server{dict: dict, token: token, kind: kind}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	url := fmt.Sprintf("http://%s/?token=%s", ln.Addr().String(), token)

	httpServer := &http.Server{Handler: srv.routes(), ReadHeaderTimeout: 5 * time.Second}
	errCh := make(chan error, 1)
	go func() {
		errCh <- httpServer.Serve(ln)
	}()

	editor := &Editor{Path: dict.Path, URL: url, server: httpServer, errCh: errCh}
	_ = openBrowser(url)
	return editor, nil
}

// Close stops the editor server.
func (e *Editor) Close() error {
	closeErr := e.server.Close()
	serveErr := <-e.errCh
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	return closeErr
}

// Run starts the local dictionary editor and blocks until Ctrl+C.
func Run(kind Kind, args []string) error {
	editor, err := Start(kind, args)
	if err != nil {
		return err
	}

	fmt.Printf("Dictionary editor for %s\n", editor.Path)
	fmt.Printf("Open %s\n", editor.URL)
	fmt.Println("Press Ctrl+C to stop.")

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	select {
	case <-sig:
		fmt.Println("\nStopping editor.")
		return editor.Close()
	case err := <-editor.errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

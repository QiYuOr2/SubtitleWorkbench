package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"github.com/QiYuOr2/SubtitleWorkbench/apps/server/web"
)

const appID = "subtitle-workbench"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	port := flag.Int("port", 8765, "loopback HTTP port")
	data := flag.String("data", "", "directory for the application database")
	devOrigin := flag.String("dev-origin", "", "allow the specified loopback Vite origin")
	devStdio := flag.Bool("dev-stdio", false, "print the listening URL and stop when stdin closes")
	open := flag.Bool("open", false, "open the app in the default browser on Windows")
	flag.Parse()

	if *port < 0 || *port > 65535 {
		return fmt.Errorf("invalid port: %d", *port)
	}
	if *devOrigin != "" && *devOrigin != "http://127.0.0.1:5173" {
		return fmt.Errorf("unsupported dev origin: %s", *devOrigin)
	}
	host := fmt.Sprintf("127.0.0.1:%d", *port)
	url := "http://" + host
	listener, err := net.Listen("tcp4", host)
	if err != nil {
		if *open && isRunning(url) {
			return openBrowser(url)
		}
		return err
	}
	defer listener.Close()
	host = listener.Addr().String()
	url = "http://" + host

	if *data == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		if runtime.GOOS == "windows" && os.Getenv("LOCALAPPDATA") != "" {
			base = os.Getenv("LOCALAPPDATA")
		}
		*data = filepath.Join(base, "SubtitleWorkbench")
	}
	if err := os.MkdirAll(*data, 0700); err != nil {
		return err
	}
	storage, err := openStore(filepath.Join(*data, "app.sqlite"))
	if err != nil {
		return err
	}
	defer storage.db.Close()

	appLog := newAppLogger(*data)
	defer appLog.Close()
	appLog.Info("server", "Subtitle Workbench 启动：%s (data: %s)", url, *data)
	runner := newJobRunner(storage, *data, appLog)
	application := api{store: storage, runner: runner, logger: appLog, host: host, devOrigin: *devOrigin, token: randomID()}
	server := &http.Server{
		Handler:           application.routes(web.Assets()),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	shutdownComplete := make(chan struct{})
	go func() {
		defer close(shutdownComplete)
		<-ctx.Done()
		shutdown, done := context.WithTimeout(context.Background(), 3*time.Second)
		defer done()
		if err := server.Shutdown(shutdown); err != nil {
			server.Close()
		}
	}()
	log.Printf("Subtitle Workbench: %s (data: %s)", url, *data)
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()
	if *devStdio {
		go func() {
			io.Copy(io.Discard, os.Stdin)
			cancel()
		}()
		fmt.Fprintln(os.Stdout, url)
	}
	if *open {
		if err := openBrowser(url); err != nil {
			log.Printf("Open the browser at %s: %v", url, err)
		}
	}
	err = <-result
	cancel()
	<-shutdownComplete
	if err != http.ErrServerClosed {
		return err
	}
	return nil
}

func isRunning(url string) bool {
	client := &http.Client{Timeout: time.Second}
	response, err := client.Get(url + "/api/health")
	if err != nil {
		return false
	}
	defer response.Body.Close()
	var health struct {
		App string `json:"app"`
	}
	return response.StatusCode == http.StatusOK && json.NewDecoder(response.Body).Decode(&health) == nil && health.App == appID
}

func openBrowser(url string) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("automatic browser opening is available on Windows")
	}
	command := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	if err := command.Start(); err != nil {
		return err
	}
	go command.Wait()
	return nil
}

func randomID() string {
	var data [16]byte
	rand.Read(data[:])
	return hex.EncodeToString(data[:])
}

package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func bindListener(host string, startPort int) (net.Listener, int, error) {
	for p := startPort; p <= startPort+20; p++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, p))
		if err == nil {
			return ln, ln.Addr().(*net.TCPAddr).Port, nil
		}
	}
	ln, err := net.Listen("tcp", host+":0")
	if err != nil {
		return nil, 0, err
	}
	return ln, ln.Addr().(*net.TCPAddr).Port, nil
}

func main() {
	host := flag.String("host", "127.0.0.1", "監聽位址")
	port := flag.Int("port", 8000, "起始連接埠")
	noBrowser := flag.Bool("no-browser", false, "啟動後不自動開啟瀏覽器")
	noBootstrap := flag.Bool("no-bootstrap", false, "停用首次啟動自動下載元件")
	binDir := flag.String("bin-dir", "", "元件存放目錄覆寫")
	downloadsDir := flag.String("downloads-dir", "", "自動存檔下載目錄覆寫")
	flag.Parse()

	eng, err := NewEngineManager(*binDir, *downloadsDir, *noBootstrap)
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化失敗: %v\n", err)
		os.Exit(1)
	}

	ln, actualPort, err := bindListener(*host, *port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "無法啟動本機連接埠: %v\n", err)
		os.Exit(1)
	}

	appURL := fmt.Sprintf("http://%s:%d", *host, actualPort)
	srv := NewServer(eng)
	httpServer := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	fmt.Println("====================================================")
	fmt.Println("  MediaDrop Windows 獨立版已啟動")
	fmt.Printf("  瀏覽器介面：%s\n", appURL)
	fmt.Printf("  下載存檔資料夾：%s\n", eng.Snapshot().DownloadsDir)
	fmt.Println("  使用時請保持此視窗開啟，按 Ctrl+C 或關閉視窗可結束。")
	fmt.Println("====================================================")

	eng.StartBootstrap()

	if !*noBrowser {
		go func() {
			time.Sleep(450 * time.Millisecond)
			_ = openBrowser(appURL)
		}()
	}

	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-stopCh
		fmt.Println("\n正在關閉 MediaDrop...")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
		srv.CleanupWorkDir()
	}()

	if err := httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "伺服器異常結束: %v\n", err)
		os.Exit(1)
	}
}

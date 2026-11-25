//go:build linux

package main

import (
	"os"
	"syscall"
	"time"

	"charm.land/log/v2"

	"github.com/mdlayher/vsock"
)

func mountFS(path string, source string, fsType string) {
	if err := os.MkdirAll(path, 0755); err != nil {
		log.Fatal("mkdir", "path", path, "error", err)
	}

	if err := syscall.Mount(source, path, fsType, 0, ""); err != nil {
		log.Fatal("mount", "path", path, "error", err)
	}
}

func setupMounts() {
	mountFS("/proc", "proc", "proc")
	mountFS("/sys", "sysfs", "sysfs")
	mountFS("/dev", "devtmpfs", "devtmpfs")
}

func main() {
	setupMounts()

	listener, err := vsock.Listen(4321, nil)
	if err != nil {
		log.Fatal("vsock listen", "error", err)
	}
	defer listener.Close()

	log.Printf("Guest listening on VSOCK port %d", 4321)

	conn, err := listener.Accept()
	if err != nil {
		log.Fatal("vsock accept", "error", err)
	}
	defer conn.Close()

	log.Print("Host connected")

	for {
		if _, err := conn.Write([]byte("hello server\n")); err != nil {
			log.Fatal("conn write", "error", err)
		}

		time.Sleep(time.Second)
	}
}

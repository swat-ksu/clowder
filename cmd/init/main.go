//go:build linux

package main

import (
	"net"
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

func switchRoot() {
	// Mount /dev/vdb
	// syscall.Chroot()
}

func main() {
	setupMounts()
	switchRoot()

	conn, err := vsock.Dial(2, 4321, nil)
	if err != nil {
		log.Fatal("dial", "error", err)
	}

	log.Print("Connected", "address", conn.RemoteAddr())

	if err := handle(conn); err != nil {
		log.Fatal("handle", "error", err)
	}
}

func handle(conn net.Conn) error {
	defer conn.Close()

	// f, err := pty.Start(exec.Command("/bin/sh"))
	// if err != nil {
	// 	return err
	// }
	// defer f.Close()

	for {
		_, err := conn.Write([]byte("hello"))
		if err != nil {
			return err
		}

		time.Sleep(time.Second)
	}
}

//go:build linux

package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"charm.land/log/v2"

	"github.com/creack/pty"
	"github.com/mdlayher/vsock"
)

func main() {
	setupEssentialMounts()

	conn, err := vsock.Dial(2, 4321, nil)
	if err != nil {
		log.Fatal("dial", "error", err)
	}

	log.Print("Connected", "address", conn.RemoteAddr())

	if err := handle(conn); err != nil {
		log.Fatal("handle", "error", err)
	}
}

func setupEssentialMounts() {
	mount("/dev", "devtmpfs", "devtmpfs")
	mount("/newroot", "/dev/vdb", "ext4")

	if err := syscall.Chroot("/newroot"); err != nil {
		log.Fatal("chroot /newroot", "error", err)
	}

	if err := os.Chdir("/"); err != nil {
		log.Fatal("chdir /", "error", err)
	}

	mount("/proc", "proc", "proc")
	mount("/sys", "sysfs", "sysfs")
	mount("/dev", "devtmpfs", "devtmpfs")
	mount("/dev/pts", "devpts", "devpts")
}

func mount(path string, source string, fsType string) {
	if err := os.MkdirAll(path, 0755); err != nil {
		log.Fatal("mkdir", "path", path, "error", err)
	}

	if err := syscall.Mount(source, path, fsType, 0, ""); err != nil {
		log.Fatal("mount", "path", path, "error", err)
	}
}

func handle(conn net.Conn) error {
	defer conn.Close()

	cmd := exec.Command("/bin/sh")

	f, err := pty.Start(cmd)
	if err != nil {
		return fmt.Errorf("starting pty: %w", err)
	}
	defer f.Close()

	var wg sync.WaitGroup

	wg.Go(func() { io.Copy(f, conn); f.Close() })
	wg.Go(func() { io.Copy(conn, f); conn.Close() })

	wg.Wait()

	if err := cmd.Process.Kill(); err != nil {
		return fmt.Errorf("killing process: %w", err)
	}

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("waiting for process: %w", err)
	}

	return nil
}

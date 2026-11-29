package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"charm.land/log/v2"
	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/activeterm"
	"charm.land/wish/v2/logging"

	"clowder/internal/vm"
)

const (
	host = "localhost"
	port = "23234"
)

func main() {
	if err := os.MkdirAll("data", 0755); err != nil {
		log.Fatal("Creating data folder", "error", err)
	}

	srv, err := wish.NewServer(
		wish.WithAddress(net.JoinHostPort(host, port)),
		wish.WithHostKeyPath(".ssh/id_ed25519"),
		wish.WithMiddleware(
			vmMiddleware(),
			activeterm.Middleware(),
			logging.Middleware(),
		),
	)

	if err != nil {
		log.Fatal("Could not start server", "error", err)
	}

	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Info("Starting SSH server", "host", host, "port", port)

		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
			log.Error("Could not start server", "error", err)
			done <- nil
		}
	}()

	<-done

	log.Info("Stopping SSH server")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
		log.Error("Could not stop server", "error", err)
	}
}

func vmMiddleware() wish.Middleware {
	return func(next ssh.Handler) ssh.Handler {
		return func(s ssh.Session) {
			vmConnection(s)
		}
	}
}

func vmConnection(sess ssh.Session) error {
	_, _, ok := sess.Pty()
	if !ok {
		panic("middleware should've enforced PTY")
	}

	tmpdir, err := os.MkdirTemp("data", "vm-*")
	if err != nil {
		return fmt.Errorf("creating tempdir: %w", err)
	}
	defer os.RemoveAll(tmpdir)

	data, err := vm.MakeVmData(tmpdir)
	if err != nil {
		return fmt.Errorf("pulling data: %w", err)
	}

	hypervisor, err := vm.NewHypervisor(tmpdir)
	if err != nil {
		return fmt.Errorf("creating hypervisor: %w", err)
	}
	defer hypervisor.Close()

	if err := hypervisor.Run(tmpdir, data, sess, sess); err != nil {
		return fmt.Errorf("run: %w", err)
	}

	<-sess.Context().Done()

	if err := sess.Exit(0); err != nil {
		log.Error("Could not exit connection", "error", err)
	}

	return nil
}

package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"charm.land/log/v2"

	"clowder/internal/vm"
)

func main() {
	if err := run(); err != nil {
		log.Fatal("fatal error", "error", err)
	}
}

func run() error {
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	if err := os.MkdirAll("data", 0755); err != nil {
		return fmt.Errorf("creating data folder: %w", err)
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

	if err := hypervisor.Run(tmpdir, data); err != nil {
		return fmt.Errorf("run: %w", err)
	}

	<-done
	log.Info("Shutting down")

	return nil
}

package vm

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"charm.land/log/v2"

	"clowder/internal/api"
)

type Hypervisor struct {
	cmd    *exec.Cmd
	client *api.ClientWithResponses
}

func NewHypervisor(tmpdir string) (hypervisor *Hypervisor, err error) {
	socketPath := filepath.Join(tmpdir, "cloud-hypervisor.sock")

	cmd := exec.Command("cloud-hypervisor", "--api-socket", "path="+socketPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting Cloud Hypervisor: %w", err)
	}

	log.Info("Cloud Hypervisor started", "pid", cmd.Process.Pid)

	defer func() {
		if err != nil {
			cmd.Process.Kill()
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	var d net.Dialer

	for {
		conn, err := d.DialContext(ctx, "unix", socketPath)
		if err == nil {
			conn.Close()
			break
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for Cloud Hypervisor socket: %w", ctx.Err())
		case <-ticker.C:
		}
	}

	httpClient := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return d.DialContext(ctx, "unix", socketPath)
			},
		},
	}

	client, err := api.NewClientWithResponses("http://localhost/api/v1", api.WithHTTPClient(httpClient))
	if err != nil {
		return nil, fmt.Errorf("creating API client: %w", err)
	}

	return &Hypervisor{cmd, client}, nil
}

func (h *Hypervisor) Run(tmpdir string, data *VmData, stdin io.Reader, stdout io.Writer) error {
	ctx := context.Background()

	ping, err := h.client.GetVmmPingWithResponse(ctx)
	if err != nil {
		return fmt.Errorf("pinging Cloud Hypervisor: %w", err)
	}
	if ping.StatusCode() != http.StatusOK {
		return fmt.Errorf("pinging Cloud Hypervisor status: %v", ping.StatusCode())
	}

	log.Print("ping", "data", ping.JSON200)

	vsockPath := filepath.Join(tmpdir, "channel.sock_4321")

	listener, err := net.Listen("unix", vsockPath)
	if err != nil {
		return fmt.Errorf("listening on %v: %w", vsockPath, err)
	}

	go func() error {
		defer listener.Close()

		stopListenerClose := context.AfterFunc(ctx, func() { listener.Close() })
		defer stopListenerClose()

		conn, err := listener.Accept()
		if err != nil {
			return fmt.Errorf("accepting vsock connection: %w", err)
		}
		defer conn.Close()

		stopConnClose := context.AfterFunc(ctx, func() { conn.Close() })
		defer stopConnClose()

		var wg sync.WaitGroup

		wg.Go(func() { io.Copy(stdout, conn) })
		wg.Go(func() { io.Copy(conn, stdin) })

		wg.Wait()

		return nil
	}()

	body := api.CreateVMJSONRequestBody{
		Console: &api.ConsoleConfig{
			Mode:   api.ConsoleModeSocket,
			Socket: new(filepath.Join(tmpdir, "console.sock")),
		},
		Cpus: &api.CpusConfig{
			BootVcpus: 1,
			MaxVcpus:  1,
		},
		Memory: &api.MemoryConfig{
			Size: 512 * 1024 * 1024,
		},
		Disks: &[]api.DiskConfig{
			{
				ImageType: new(api.ImageTypeRaw),
				Path:      new(data.initfs),
			},
			{
				ImageType: new(api.ImageTypeRaw),
				Path:      new(data.rootfs),
			},
		},
		Vsock: &api.VsockConfig{
			Cid:    3,
			Socket: filepath.Join(tmpdir, "channel.sock"),
		},
		Payload: api.PayloadConfig{
			Cmdline: new("console=hvc0 root=/dev/vda rw init=/clowder/init"),
			Kernel:  new(os.Getenv("KERNEL")),
		},
	}

	create, err := h.client.CreateVMWithResponse(ctx, body)
	if err != nil {
		return fmt.Errorf("creating Cloud Hypervisor VM: %w", err)
	}
	if create.StatusCode() != http.StatusNoContent {
		return fmt.Errorf("creating Cloud Hypervisor VM status: %v", create.StatusCode())
	}

	boot, err := h.client.BootVMWithResponse(ctx)
	if err != nil {
		return fmt.Errorf("booting Cloud Hypervisor VM: %w", err)
	}
	if boot.StatusCode() != http.StatusNoContent {
		return fmt.Errorf("booting Cloud Hypervisor VM status: %v", boot.StatusCode())
	}

	info, err := h.client.GetVmInfoWithResponse(ctx)
	if err != nil {
		return fmt.Errorf("querying Cloud Hypervisor VM: %w", err)
	}
	if info.StatusCode() != http.StatusOK {
		return fmt.Errorf("querying Cloud Hypervisor VM status: %v", info.StatusCode())
	}

	log.Print("info", "data", info.JSON200)

	return nil
}

func (h *Hypervisor) Close() error {
	ctx := context.Background()

	shutdown, err := h.client.ShutdownVMMWithResponse(ctx)
	if err != nil {
		return fmt.Errorf("shutting down Cloud Hypervisor: %w", err)
	}
	if shutdown.StatusCode() != http.StatusNoContent {
		return fmt.Errorf("shutting down Cloud Hypervisor status: %v", shutdown.StatusCode())
	}

	if err := h.cmd.Wait(); err != nil {
		return fmt.Errorf("waiting for Cloud Hypervisor: %w", err)
	}

	return nil
}

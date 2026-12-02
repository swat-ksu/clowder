package vm

import (
	"context"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"sync"
)

func CreateVSockServer(ctx context.Context, data *VmData, ptyDst io.Writer, ptySrc io.Reader) error {
	vsockPath := filepath.Join(data.tmpdir, "channel.sock_4321")

	listener, err := net.Listen("unix", vsockPath)
	if err != nil {
		return fmt.Errorf("listening on %v: %w", vsockPath, err)
	}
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

	wg.Go(func() { io.Copy(ptyDst, conn) })
	wg.Go(func() { io.Copy(conn, ptySrc) })

	wg.Wait()

	return nil
}

package power

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"testing"
)

func TestNUTRead(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		scanner := bufio.NewScanner(conn)
		if !scanner.Scan() || scanner.Text() != "LIST UPS" {
			done <- fmt.Errorf("expected LIST UPS")
			return
		}
		fmt.Fprintln(conn, "BEGIN LIST UPS\nUPS sample \"Test UPS\"\nEND LIST UPS")
		if !scanner.Scan() || scanner.Text() != "LIST VAR sample" {
			done <- fmt.Errorf("expected LIST VAR sample")
			return
		}
		fmt.Fprintln(conn, "BEGIN LIST VAR sample\nVAR sample ups.realpower \"24.5\"\nVAR sample input.voltage \"230\"\nVAR sample input.current \"0.2\"\nVAR sample battery.charge \"95\"\nEND LIST VAR sample")
		done <- nil
	}()
	s := New(listener.Addr().String(), "").Collect(context.Background(), t.TempDir())
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if s.NUTStatus != "connected" || len(s.Readings) != 3 || s.Readings[0].Power == nil || *s.Readings[0].Power != 24.5 {
		t.Fatalf("unexpected UPS readings: %+v", s)
	}
	if s.Readings[1].Power != nil || s.Input != nil || s.System != nil {
		t.Fatal("UPS scope or apparent power mistaken for host watts")
	}
}

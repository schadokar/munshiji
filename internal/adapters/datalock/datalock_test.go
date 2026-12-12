package datalock

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestLock_T19_01_SecondAcquireFails(t *testing.T) {
	dir := t.TempDir()
	l, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(dir); err == nil || !strings.Contains(err.Error(), "another munshiji is already using "+dir) {
		t.Fatalf("second acquire: %v", err)
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
	l, err = Acquire(dir)
	if err != nil {
		t.Fatalf("after release: %v", err)
	}
	l.Release()
}

func TestLock_T19_02_AcrossProcesses(t *testing.T) {
	if dir := os.Getenv("DATALOCK_HOLD"); dir != "" { // child: hold the lock until killed
		if _, err := Acquire(dir); err != nil {
			os.Exit(2)
		}
		os.Stdout.WriteString("held\n")
		select {}
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=TestLock_T19_02_AcrossProcesses")
	cmd.Env = append(os.Environ(), "DATALOCK_HOLD="+dir)
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	buf := make([]byte, 5)
	if _, err := out.Read(buf); err != nil || string(buf) != "held\n" {
		t.Fatalf("child did not take the lock: %q %v", buf, err)
	}
	if _, err := Acquire(dir); err == nil {
		t.Fatal("acquired while the child holds it")
	}
	cmd.Process.Kill() // no clean release
	cmd.Wait()
	l, err := Acquire(dir)
	if err != nil {
		t.Fatalf("after child died: %v", err)
	}
	l.Release()
}

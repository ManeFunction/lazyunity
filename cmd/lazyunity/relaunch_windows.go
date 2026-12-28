package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
)

// relaunch runs the lazyunity at exe, just updated, and exits as it does.
// Windows cannot replace a process, so this one waits, for the shell not to
// take the terminal back.
func relaunch(exe string) error {
	// Not signal.Ignore: on Windows it leaves Ctrl+C to the system, which ends
	// this process. Nobody needs to read the channel.
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		os.Exit(exit.ExitCode())
	}
	return err
}

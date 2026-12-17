//go:build coreworkers

package main

import "errors"

func dispatchHelper(args []string) (bool, error) {
	if len(args) > 0 {
		switch args[0] {
		case "--helper-run", "--install-helper", "--uninstall-helper":
			return true, errors.New("the ordinary-user Core Preview cannot run as a privileged service")
		}
	}
	return false, nil
}

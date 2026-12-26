//go:build !linux

package tools

import "errors"

func diskMB(string) (total, free uint64, err error) {
	return 0, 0, errors.New("solo disponible en Linux")
}

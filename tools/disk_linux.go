package tools

import "syscall"

func diskMB(path string) (total, free uint64, err error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return 0, 0, err
	}
	return fs.Blocks * uint64(fs.Bsize) >> 20, fs.Bavail * uint64(fs.Bsize) >> 20, nil
}

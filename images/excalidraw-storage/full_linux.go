package main

import "syscall"

func (s *store) full() bool {
	var st syscall.Statfs_t
	if err := syscall.Statfs(s.root, &st); err != nil || st.Blocks == 0 {
		return false
	}
	return float64(st.Bavail)/float64(st.Blocks) < s.minFree
}

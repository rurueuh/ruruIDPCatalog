//go:build !linux

package main

func (s *store) full() bool { return false }

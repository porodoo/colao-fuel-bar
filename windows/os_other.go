//go:build !windows

package main

import "os/exec"

// Máy không phải Windows chỉ dùng để chạy test và tạo file icon.
const exeExt = ""

func hideConsole(*exec.Cmd) {}

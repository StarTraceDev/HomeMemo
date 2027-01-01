//go:build production

// 文件对话框的系统框架链接。Framework linking for file dialogs.

package main

// 直接用 go build 构建时，补齐 Wails 文件对话框所需的系统框架。

// #cgo LDFLAGS: -framework UniformTypeIdentifiers
import "C"

package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"MaaNotify/internal/config"
	"MaaNotify/internal/desktop"
	"MaaNotify/internal/notify"
	"MaaNotify/internal/server"
)

var version = "dev"

//go:embed LICENSE THIRD_PARTY_NOTICES.txt
//go:embed web/index.html web/app.css web/app.js web/mark.png web/flight.svg
//go:embed web/icons/*.png web/icons/*.svg web/icons/*.jpg web/icons/NOTICE.txt
var assets embed.FS

//go:embed web/mark.png
var icon desktop.Icon

func parseSend(exe string, args []string) (notify.Options, error) {
	opts := notify.Options{Executable: exe, AutoPort: true}
	f := flag.NewFlagSet("MaaNotify send", flag.ContinueOnError)
	f.IntVar(&opts.Port, "port", 0, "仅连接指定的 MXU 端口（省略时自动查找 12701–12710）")
	f.StringVar(&opts.Instance, "instance", "", "实例 ID 或唯一名称")
	f.BoolVar(&opts.DryRun, "dry-run", false, "仅在终端显示预览，不发送")
	if err := f.Parse(args); err != nil {
		return opts, err
	}
	f.Visit(func(option *flag.Flag) {
		if option.Name == "port" {
			opts.AutoPort = false
		}
	})
	if !opts.AutoPort && (opts.Port < 1 || opts.Port > 65535) {
		return opts, errors.New("端口必须在 1–65535 之间")
	}
	if f.NArg() != 0 {
		return opts, errors.New("请检查调用参数")
	}
	return opts, nil
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("MaaNotify", version)
		return
	}
	base, err := os.UserConfigDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "无法定位用户配置目录")
		os.Exit(1)
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "无法定位程序路径")
		os.Exit(1)
	}
	s := config.New(filepath.Join(base, config.Service))
	switch {
	case len(os.Args) == 1:
		err = server.Run(s, exe, version, assets, icon)
	case os.Args[1] == "send":
		var opts notify.Options
		opts, err = parseSend(exe, os.Args[2:])
		if err == nil {
			opts.Alert = notify.WhenEnabled(s, icon.Notify)
			err = notify.Dispatch(s, opts)
		}
	case os.Args[1] == "-h" || os.Args[1] == "--help":
		fmt.Println("MaaNotify  打开管理界面\nMaaNotify send [--port 端口] [--instance 实例] [--dry-run]\n省略端口时查找本机 12701–12710，指定端口时只连接该端口。\nMaaNotify --version")
		return
	default:
		err = errors.New("请使用 MaaNotify --help 查看用法")
	}
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

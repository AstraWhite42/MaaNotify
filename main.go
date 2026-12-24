package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"MaaNotify/internal/config"
	"MaaNotify/internal/notify"
	"MaaNotify/internal/server"
)

var version = "dev"

//go:embed LICENSE THIRD_PARTY_NOTICES.txt
//go:embed web/index.html web/app.css web/app.js web/mark.png web/flight.svg
//go:embed web/icons/*.png web/icons/*.svg web/icons/*.jpg web/icons/NOTICE.txt
var assets embed.FS

func send(s *config.Store, exe string, args []string) error {
	opts := notify.Options{Executable: exe}
	f := flag.NewFlagSet("MaaNotify send", flag.ContinueOnError)
	f.IntVar(&opts.Port, "port", 12701, "MXU 本机 Web 服务端口")
	f.StringVar(&opts.Instance, "instance", "", "实例 ID 或唯一名称")
	f.BoolVar(&opts.DryRun, "dry-run", false, "仅在终端显示预览，不发送")
	if err := f.Parse(args); err != nil {
		return err
	}
	if opts.Port < 1 || opts.Port > 65535 || f.NArg() != 0 {
		return errors.New("请检查调用参数")
	}
	return notify.Dispatch(s, opts)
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
		err = server.Run(s, exe, version, assets)
	case os.Args[1] == "send":
		err = send(s, exe, os.Args[2:])
	case os.Args[1] == "-h" || os.Args[1] == "--help":
		fmt.Println("MaaNotify  打开管理界面\nMaaNotify send [--port 12701] [--instance 实例] [--dry-run]\nMaaNotify --version")
		return
	default:
		err = errors.New("请使用 MaaNotify --help 查看用法")
	}
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

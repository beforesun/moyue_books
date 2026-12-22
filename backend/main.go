package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"my-books/backend/config"
	"my-books/backend/handlers"
	"my-books/backend/logger"
	"my-books/backend/routes"
	"my-books/backend/services"
)

func main() {
	// 加载配置（支持配置文件与环境变量，兼容飞牛 fpk 目录约定）
	config.Load()

	// 初始化运行日志：输出到控制台 + <data_dir>/logs/moyue.log（按大小轮转）。
	// config.Load 期间的诊断日志已由 logger 包缓冲，初始化后一并写入文件
	if err := logger.Init(config.LogLevel(), filepath.Join(config.DataDir(), "logs")); err != nil {
		log.Printf("warn: 运行日志初始化失败，日志仅输出到控制台: %v", err)
	}

	// 确保数据目录与上传目录存在
	for _, dir := range []string{
		config.DataDir(),
		filepath.Join(config.UploadDir(), "books"),
		filepath.Join(config.UploadDir(), "covers"),
		filepath.Join(config.UploadDir(), "temp"),
		services.AudiobookRoot(),
	} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatal("failed to create directory:", err)
		}
	}

	// 初始化数据库
	config.InitDB()

	// 恢复中断的有声书生成任务（服务重启场景）
	services.RecoverInterruptedAudiobooks()

	// 启动媒体库文件夹监听：目录下文件变动时自动触发一次扫描（替代原定时轮询）。
	handlers.StartLibraryWatcher()

	// 设置路由
	r := routes.SetupRouter()

	// serve 用同一套路由同时服务 Unix Socket 与 TCP 监听。
	serve := func(ln net.Listener, name string) {
		if err := (&http.Server{Handler: r}).Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("failed to serve %s: %v", name, err)
		}
	}

	// 统一网关模式：监听 Unix Socket（由飞牛网关反代），请求保留 /app/moyue 前缀。
	// Socket 必须放在 target 目录（${TRIM_APPDEST}），文件名与 ui/config 的 gatewaySocket 一致。
	var gwLn net.Listener
	if socket := config.GatewaySocket(); socket != "" {
		os.Remove(socket) // 清理上次残留的 socket 文件
		ln, err := net.Listen("unix", socket)
		if err != nil {
			log.Fatal("failed to listen unix socket:", err)
		}
		os.Chmod(socket, 0660) // 应用用户与网关进程可读写，避免他用户访问
		gwLn = ln
		log.Println("Server listening on unix socket:", socket)
	}

	// TCP 直连端口：默认关闭（统一网关模式）或仅回环（本地/独立部署），
	// 避免绑定 [::]/0.0.0.0 导致服务（含公网 IPv6）直接暴露。
	// 仅当用户通过 MB_LISTEN 显式选择后才监听，并打印明确的安全风险提示。
	tcpAddr := config.TCPListenAddr()
	var tcpLn net.Listener
	if tcpAddr != "" {
		if config.PublicListenEnabled() {
			log.Printf("[安全警告] TCP 将监听所有网卡（含公网 IPv6）：%s —— 服务会被直接暴露到网络，"+
				"任何能访问该地址的人都可尝试登录；请确认已配置鉴权与防火墙，否则请勿开启。", tcpAddr)
		}
		ln, err := net.Listen("tcp", tcpAddr)
		if err != nil {
			log.Fatal("failed to listen tcp:", err)
		}
		tcpLn = ln
		log.Println("Server listening on tcp:", tcpAddr)
	} else {
		log.Println("TCP direct access disabled; only unix socket / loopback is available")
	}

	// 至少一个监听入口：TCP 在前台阻塞，Unix Socket 退居后台；未开启 TCP 时由 Socket 阻塞。
	switch {
	case tcpLn != nil && gwLn != nil:
		go serve(gwLn, "unix socket")
		serve(tcpLn, "tcp "+tcpAddr)
	case tcpLn != nil:
		serve(tcpLn, "tcp "+tcpAddr)
	case gwLn != nil:
		serve(gwLn, "unix socket")
	default:
		log.Fatal("no listener configured: set FNNAS_GATEWAY_SOCKET or MB_LISTEN")
	}
}

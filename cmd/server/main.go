// MAX Control is a local, standalone controller for original-firmware MAX! Cubes.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"maxcontrol/internal/appinfo"
	"maxcontrol/internal/cube"
	"maxcontrol/internal/diagnostics"
	"maxcontrol/internal/history"
	"maxcontrol/internal/httpapi"
	"maxcontrol/internal/planner"
	"maxcontrol/web"
)

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	address := flag.String("cube", env("MAX_CUBE", ""), "initial manual Cube host[:port]; blank uses discovery (saved settings take precedence)")
	listen := flag.String("listen", env("MAX_LISTEN", "127.0.0.1:8080"), "HTTP listen address")
	directory := flag.String("data", env("MAX_DATA", ""), "data directory (default: user configuration directory/max-control)")
	zone := flag.String("cube-timezone", env("MAX_CUBE_TIMEZONE", ""), "app timezone override; normally detected from the Cube")
	allowedHost := flag.String("allowed-host", env("MAX_ALLOWED_HOST", ""), "comma-separated reverse proxy hostnames")
	historyDefault, historyParseError := strconv.Atoi(env("MAX_HISTORY_MIB", "16"))
	if historyParseError != nil {
		log.Fatal("MAX_HISTORY_MIB must be an integer")
	}
	historyMiB := flag.Int("history-mib", historyDefault, "temperature history disk cap in MiB (1–256)")
	demo := flag.Bool("demo", false, "simulate devices without connecting to heating hardware")
	version := flag.Bool("version", false, "print version and exit")
	licenses := flag.Bool("licenses", false, "print embedded licence notices and exit")
	flag.Parse()
	if *version {
		fmt.Println("MAX Control", appinfo.Version)
		return
	}
	if *licenses {
		fmt.Print(appinfo.Licenses)
		return
	}
	if *directory == "" {
		base, e := os.UserConfigDir()
		if e != nil {
			log.Fatal("Cannot locate user configuration directory; use --data: ", e)
		}
		*directory = filepath.Join(base, "max-control")
		if *demo {
			*directory = filepath.Join(*directory, "demo")
		}
	}
	if *historyMiB < 1 || *historyMiB > 256 {
		log.Fatal("--history-mib must be between 1 and 256")
	}
	logs := diagnostics.New(*directory)
	logs.Add("INFO", "server", "Starting MAX Control "+appinfo.Version, "", "")
	client := cube.New(*address, *directory, *demo)
	if e := client.SetTimezone(*zone); e != nil {
		log.Fatal(e)
	}
	client.SetLogger(logs)
	plan, e := planner.New(*directory, client)
	if e != nil {
		log.Fatal(e)
	}
	plan.SetLogger(logs)
	assets, e := fs.Sub(web.Assets, "dist")
	if e != nil {
		log.Fatal(e)
	}
	temperatures, historyError := history.Open(*directory, int64(*historyMiB)*1024*1024)
	if historyError != nil {
		logs.Add("ERROR", "history", "Cannot open temperature history: "+historyError.Error(), "", "")
	}
	// Do not dispatch recovered work until all required state has loaded.
	go client.Run()
	go plan.Run()
	if temperatures != nil {
		go temperatures.Run(client.Snapshot, logs)
	}
	handler := httpapi.NewWithHistory(client, plan, logs, assets, temperatures, strings.FieldsFunc(*allowedHost, func(r rune) bool { return r == ',' })...)
	server := &http.Server{Addr: *listen, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	fmt.Printf("MAX Control %s\nOpen http://%s\nData: %s\n", appinfo.Version, *listen, *directory)
	log.Fatal(server.ListenAndServe())
}

package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"opengon/internal/config"
	mailmgr "opengon/internal/mail"
	"opengon/internal/packages"
	rtmgr "opengon/internal/runtime"
	"opengon/internal/service"
	"opengon/internal/ssl"
	"opengon/internal/system"
	"opengon/internal/tools"
	"opengon/internal/vhost"
)

func main() {
	if len(os.Args) < 2 {
		printHelp()
		return
	}

	cfgMgr, err := config.NewManager()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing config: %v\n", err)
		os.Exit(1)
	}

	svcMgr := service.NewManager(cfgMgr)
	vhostMgr := vhost.NewManager(cfgMgr)
	rtMgr := rtmgr.NewManager(cfgMgr)
	pkgMgr := packages.NewManager(cfgMgr, func(src, lvl, msg string) {
		fmt.Printf("[%s] %s\n", src, msg)
	})
	toolsMgr := tools.NewManager(cfgMgr, pkgMgr, func(src, lvl, msg string) {
		fmt.Printf("[%s] %s\n", src, msg)
	})

	cmd := strings.ToLower(os.Args[1])
	switch cmd {
	case "sendmail":
		raw, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading email from stdin: %v\n", err)
			os.Exit(1)
		}
		mm := mailmgr.NewManager(cfgMgr.Get().RootDir)
		if err := mm.SendRawRFC822(raw); err != nil {
			fmt.Fprintf(os.Stderr, "OpenGon sendmail error: %v\n", err)
			os.Exit(1)
		}
		return

	case "status":
		cfg := cfgMgr.Get()
		fmt.Printf("OpenGon CLI — Root: %s | WWW: %s\n\n", cfg.RootDir, cfg.WWWDir)
		fmt.Printf("%-14s %-22s %-14s %-6s %s\n", "ID", "SERVICE", "STATUS", "PORT", "VERSION")
		fmt.Println(strings.Repeat("-", 82))
		for _, s := range svcMgr.List() {
			ver := s.Version
			if ver == "" {
				ver = "-"
			}
			fmt.Printf("%-14s %-22s %-14s %-6d %s\n", s.ID, s.Name, s.Status, s.Port, ver)
		}

	case "sites":
		sites, err := vhostMgr.ListSites()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error listing sites: %v\n", err)
			os.Exit(1)
		}
		if len(sites) == 0 {
			fmt.Printf("No sites found in %s\n", cfgMgr.Get().WWWDir)
			return
		}
		fmt.Printf("%-20s %-24s %-12s %s\n", "PROJECT", "DOMAIN", "FRAMEWORK", "URL")
		fmt.Println(strings.Repeat("-", 80))
		for _, s := range sites {
			fmt.Printf("%-20s %-24s %-12s %s\n", s.Name, s.Domain, s.Framework, s.URL)
		}

	case "create":
		if len(os.Args) < 3 {
			fmt.Println("Usage: opengon-cli create <name> [php|html|api|laravel|wordpress|codeigniter|symfony|vite]")
			os.Exit(1)
		}
		name := os.Args[2]
		tpl := "php"
		if len(os.Args) >= 4 {
			tpl = strings.ToLower(os.Args[3])
		}
		switch tpl {
		case "laravel", "wordpress", "codeigniter", "symfony", "vite":
			dir, err := pkgMgr.CreateFrameworkProject(name, tpl)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Created %s project at %s\n", tpl, dir)
		default:
			site, err := vhostMgr.CreateQuickSite(name, tpl)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Created %s site at %s\nURL: %s\n", tpl, site.Path, site.URL)
		}

	case "php-ext":
		exts, iniPath, err := rtMgr.ListPHPExtensions()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if len(os.Args) >= 4 {
			action := strings.ToLower(os.Args[2])
			extName := os.Args[3]
			enable := action == "enable" || action == "on"
			if err := rtMgr.TogglePHPExtension(extName, enable); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("PHP extension %s -> %s (%s)\n", extName, action, iniPath)
			return
		}
		fmt.Printf("php.ini: %s\n\n", iniPath)
		for _, e := range exts {
			mark := "[ ]"
			if e.Enabled {
				mark = "[x]"
			}
			fmt.Printf("  %s %s\n", mark, e.Name)
		}

	case "packages":
		if len(os.Args) >= 4 && os.Args[2] == "install" {
			if err := pkgMgr.InstallPackage(os.Args[3]); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			return
		}
		fmt.Printf("%-14s %-32s %-10s %s\n", "ID", "PACKAGE", "STATUS", "DESCRIPTION")
		fmt.Println(strings.Repeat("-", 92))
		for _, p := range pkgMgr.RefreshCatalog() {
			st := "available"
			if p.Installed {
				st = "installed"
			}
			fmt.Printf("%-14s %-32s %-10s %s\n", p.ID, p.Name, st, p.Description)
		}

	case "db":
		if len(os.Args) >= 4 && os.Args[2] == "create" {
			if err := toolsMgr.CreateDatabase(os.Args[3], "root", ""); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			return
		}
		fmt.Println("Usage: opengon-cli db create <dbname>")

	case "path-add":
		msg, err := toolsMgr.AddToPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(msg)

	case "vhost":
		res, err := vhostMgr.SyncAll()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error syncing vhosts: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Sites: %d | Nginx configs: %d | Apache configs: %d\n", res.SitesCount, res.NginxWritten, res.ApacheWritten)
		fmt.Printf("Hosts: %s\n", res.HostsMessage)

	case "ssl":
		sites, _ := vhostMgr.ListSites()
		domains := make([]string, 0, len(sites))
		for _, s := range sites {
			domains = append(domains, s.Domain)
		}
		info, err := ssl.GenerateLocalCerts(cfgMgr.SSLDir(), domains)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error generating SSL: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Generated local SSL certificates:\n  CA:   %s\n  Cert: %s\n  Key:  %s\n", info.CAPath, info.CertPath, info.KeyPath)

	case "doctor":
		info := system.GetSystemInfo()
		fmt.Printf("OpenGon Doctor — %s/%s (%d CPUs)\n\n", info.OS, info.Arch, info.NumCPU)
		for k, v := range info.Tools {
			fmt.Printf("  %-10s : %s\n", k, v)
		}

	default:
		printHelp()
	}
}

func printHelp() {
	fmt.Println(`OpenGon CLI — Free & Open-Source Universal Dev Environment (Laragon Full Edition)

Usage:
  opengon-cli status                             Show discovered services and ports
  opengon-cli sites                              List local projects in www/
  opengon-cli create <name> [tpl]                Quick-create (php|html|api|laravel|wordpress|codeigniter|symfony|vite)
  opengon-cli php-ext [enable|disable <ext>]     List or toggle php.ini extensions
  opengon-cli packages [install <id>]            List or install Quick-Add packages (adminer, phpmyadmin, ...)
  opengon-cli db create <dbname>                 Create a MySQL/MariaDB database
  opengon-cli path-add                           Add OpenGon runtimes to User PATH
  opengon-cli vhost                              Generate Nginx/Apache vhosts and sync hosts file
  opengon-cli ssl                                Generate local Root CA & SAN SSL certificates
  opengon-cli doctor                             Check installed runtimes`)
}
